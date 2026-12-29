package execution

import (
	"context"
	"sync"
	"time"

	"github.com/zirolith/Kyro/internal/secureid"
	"github.com/zirolith/Kyro/internal/session"
)

const (
	// DefaultGlobalLimit bounds accepted in-flight mock jobs per process.
	DefaultGlobalLimit = 4
	// DefaultPerSessionLimit bounds active jobs per session.
	DefaultPerSessionLimit  = 2
	lifecycleFailureTimeout = 2 * time.Second
)

// JobTx is the transaction-scoped repository surface used during serialized
// job admission.
type JobTx interface {
	FindJobByIdempotency(ctx context.Context, sessionID string, keyHash []byte, now time.Time) (Job, bool, error)
	CountActiveJobs(ctx context.Context, sessionID string) (int, error)
	InsertJob(ctx context.Context, job Job) error
}

// Store is the persistence boundary for execution jobs.
type Store interface {
	FindJobByIdempotency(ctx context.Context, sessionID string, keyHash []byte, now time.Time) (Job, bool, error)
	WithLockedActiveSession(ctx context.Context, sessionID string, now time.Time, fn func(context.Context, JobTx, time.Time) error) error
	GetOwnedJob(ctx context.Context, jobID, sessionID string, now time.Time) (Job, error)
	CancelOwnedJob(ctx context.Context, jobID, sessionID string, now time.Time) (Job, error)
	ClaimJob(ctx context.Context, jobID string, now time.Time) (Job, bool, error)
	CompleteMockJob(ctx context.Context, jobID string, now time.Time) (Job, bool, error)
	CancelRequestedJob(ctx context.Context, jobID string, now time.Time) (Job, bool, error)
	FailJob(ctx context.Context, jobID string, now time.Time) (bool, error)
	GetJob(ctx context.Context, jobID string) (Job, bool, error)
	ReconcileShutdown(ctx context.Context, now time.Time) error
}

// Options configures the bounded mock execution service.
type Options struct {
	GlobalLimit     int
	PerSessionLimit int
	JobRetention    time.Duration
	Now             func() time.Time
	IDGenerator     func() (string, error)
}

// Service owns the process-local mock scheduler and lifecycle transitions.
type Service struct {
	store           Store
	globalLimit     int
	perSessionLimit int
	jobRetention    time.Duration
	now             func() time.Time
	newID           func() (string, error)

	sem    chan struct{}
	runCtx context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	stopping bool
	wg       sync.WaitGroup

	fatalOnce sync.Once
	fatalCh   chan error

	// afterClaim is a test-only seam for controlling lifecycle races.
	afterClaim func(context.Context)
}

// NewService constructs a bounded mock execution service.
func NewService(store Store, opts Options) *Service {
	if opts.GlobalLimit <= 0 {
		opts.GlobalLimit = DefaultGlobalLimit
	}
	if opts.PerSessionLimit <= 0 {
		opts.PerSessionLimit = DefaultPerSessionLimit
	}
	if opts.JobRetention <= 0 {
		opts.JobRetention = DefaultJobRetention
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.IDGenerator == nil {
		opts.IDGenerator = secureid.NewUUID
	}
	runCtx, cancel := context.WithCancel(context.Background())
	return &Service{
		store:           store,
		globalLimit:     opts.GlobalLimit,
		perSessionLimit: opts.PerSessionLimit,
		jobRetention:    opts.JobRetention,
		now:             opts.Now,
		newID:           opts.IDGenerator,
		sem:             make(chan struct{}, opts.GlobalLimit),
		runCtx:          runCtx,
		cancel:          cancel,
		fatalCh:         make(chan error, 1),
	}
}

// Submit validates and admits a metadata-only mock job. Matching replays and
// different-body conflicts are decided before any per-session or global
// capacity rejection.
func (s *Service) Submit(ctx context.Context, auth session.Auth, key string, req SubmitRequest) (SubmitResult, error) {
	if !s.isAccepting() {
		return SubmitResult{}, ErrShuttingDown
	}
	if err := ValidateIdempotencyKey(key); err != nil {
		return SubmitResult{}, err
	}
	if err := ValidateSubmit(req); err != nil {
		return SubmitResult{}, err
	}

	now := s.now().UTC()
	keyHash := IdempotencyKeyHash(auth.RawToken, key)
	existing, found, err := s.store.FindJobByIdempotency(ctx, auth.Session.ID, keyHash, now)
	if err != nil {
		return SubmitResult{}, err
	}
	if found {
		return compareReplay(existing, auth.RawToken, req)
	}
	profile, ok := MockProfileFor(req.Language)
	if !ok {
		return SubmitResult{}, &ValidationError{Field: "language", Message: "must be a supported language identifier"}
	}
	fingerprint := RequestFingerprint(auth.RawToken, req.Language, req.Source, req.Stdin, profile)

	var result SubmitResult
	var outcome error
	var created bool
	var acquired *semaphoreSlot

	err = s.store.WithLockedActiveSession(ctx, auth.Session.ID, now, func(txCtx context.Context, tx JobTx, sessionExpiresAt time.Time) error {
		if !s.isAccepting() {
			outcome = ErrShuttingDown
			return nil
		}

		// Recheck under the session lock before any capacity check so a
		// concurrent creator that won the key is replayed or conflicted.
		existing, found, err := tx.FindJobByIdempotency(txCtx, auth.Session.ID, keyHash, now)
		if err != nil {
			return err
		}
		if found {
			replayed, replayErr := compareReplay(existing, auth.RawToken, req)
			if replayErr != nil {
				outcome = replayErr
				return nil
			}
			result = replayed
			return nil
		}

		active, err := tx.CountActiveJobs(txCtx, auth.Session.ID)
		if err != nil {
			return err
		}
		if active >= s.perSessionLimit {
			outcome = ErrSessionLimit
			return nil
		}

		slot, ok := s.tryAcquire()
		if !ok {
			outcome = ErrCapacity
			return nil
		}
		acquired = slot

		id, err := s.newID()
		if err != nil {
			slot.Release()
			acquired = nil
			return err
		}
		expiresAt := now.Add(s.jobRetention)
		if sessionExpiresAt.Before(expiresAt) {
			expiresAt = sessionExpiresAt
		}
		job := Job{
			ID:                  id,
			SessionID:           auth.Session.ID,
			IdempotencyKeyHash:  keyHash,
			RequestFingerprint:  fingerprint,
			LanguageID:          req.Language,
			ResolvedMockProfile: profile,
			Status:              StatusQueued,
			Phase:               PhaseQueue,
			CreatedAt:           now,
			UpdatedAt:           now,
			ExpiresAt:           expiresAt,
		}
		if err := tx.InsertJob(txCtx, job); err != nil {
			slot.Release()
			acquired = nil
			return err
		}
		result = SubmitResult{Job: job}
		created = true
		return nil
	})
	if err != nil {
		if acquired != nil {
			acquired.Release()
			// The insert callback completed, so a later error is an ambiguous
			// commit/session-finalization failure. Stop admission and let
			// startup or shutdown reconciliation resolve any committed row.
			s.reportFatal(err)
		}
		return SubmitResult{}, err
	}
	if !created {
		if acquired != nil {
			acquired.Release()
		}
		if outcome != nil {
			return SubmitResult{}, outcome
		}
		if result.Job.ID == "" {
			return SubmitResult{}, ErrInvariant
		}
		return result, nil
	}
	if acquired == nil {
		return SubmitResult{}, ErrInvariant
	}
	if !s.launch(result.Job.ID, acquired) {
		acquired.Release()
		return SubmitResult{}, ErrShuttingDown
	}
	return result, nil
}

func compareReplay(existing Job, rawSessionToken string, req SubmitRequest) (SubmitResult, error) {
	candidate := RequestFingerprint(
		rawSessionToken,
		req.Language,
		req.Source,
		req.Stdin,
		existing.ResolvedMockProfile,
	)
	if !EqualDigest(candidate, existing.RequestFingerprint) {
		return SubmitResult{}, ErrIdempotencyConflict
	}
	return SubmitResult{Job: existing, Replayed: true}, nil
}

// Get returns a job only when it is owned by auth's active session.
func (s *Service) Get(ctx context.Context, auth session.Auth, jobID string) (Job, error) {
	return s.store.GetOwnedJob(ctx, jobID, auth.Session.ID, s.now().UTC())
}

// Cancel requests cancellation for an owned job.
func (s *Service) Cancel(ctx context.Context, auth session.Auth, jobID string) (Job, error) {
	return s.store.CancelOwnedJob(ctx, jobID, auth.Session.ID, s.now().UTC())
}

type semaphoreSlot struct {
	once    sync.Once
	release func()
}

func (s *semaphoreSlot) Release() {
	s.once.Do(s.release)
}

func (s *Service) tryAcquire() (*semaphoreSlot, bool) {
	select {
	case s.sem <- struct{}{}:
		return &semaphoreSlot{release: func() { <-s.sem }}, true
	default:
		return nil, false
	}
}

func (s *Service) isAccepting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.stopping
}

func (s *Service) launch(jobID string, slot *semaphoreSlot) bool {
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return false
	}
	s.wg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.wg.Done()
		defer slot.Release()
		s.runMockJob(s.runCtx, jobID)
	}()
	return true
}

func (s *Service) runMockJob(ctx context.Context, jobID string) {
	now := s.now().UTC()
	_, claimed, err := s.store.ClaimJob(ctx, jobID, now)
	if err != nil {
		s.handleLifecycleFailure(ctx, jobID, err)
		return
	}
	if !claimed {
		if err := s.reconcileZeroClaim(ctx, jobID); err != nil {
			s.handleLifecycleFailure(ctx, jobID, err)
		}
		return
	}

	if s.afterClaim != nil {
		s.afterClaim(ctx)
	}
	if ctx.Err() != nil {
		return
	}

	_, completed, err := s.store.CompleteMockJob(ctx, jobID, s.now().UTC())
	if err != nil {
		s.handleLifecycleFailure(ctx, jobID, err)
		return
	}
	if completed {
		return
	}
	if err := s.reconcileZeroCompletion(ctx, jobID); err != nil {
		s.handleLifecycleFailure(ctx, jobID, err)
	}
}

func (s *Service) reconcileZeroClaim(ctx context.Context, jobID string) error {
	if ctx.Err() != nil {
		return nil
	}
	job, found, err := s.store.GetJob(ctx, jobID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	switch {
	case job.Status == StatusCancelRequested:
		_, _, err = s.store.CancelRequestedJob(ctx, jobID, s.now().UTC())
		return err
	case job.Status.Terminal():
		return nil
	case job.Status == StatusQueued:
		// The owning session became inactive before claim; cleanup handles it.
		return nil
	default:
		return ErrInvariant
	}
}

func (s *Service) reconcileZeroCompletion(ctx context.Context, jobID string) error {
	if ctx.Err() != nil {
		return nil
	}
	job, found, err := s.store.GetJob(ctx, jobID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	switch {
	case job.Status == StatusCancelRequested:
		_, _, err = s.store.CancelRequestedJob(ctx, jobID, s.now().UTC())
		return err
	case job.Status.Terminal():
		return nil
	default:
		return ErrInvariant
	}
}

func (s *Service) handleLifecycleFailure(ctx context.Context, jobID string, lifecycleErr error) {
	if ctx.Err() != nil {
		return
	}
	failCtx, cancel := context.WithTimeout(context.Background(), lifecycleFailureTimeout)
	_, _ = s.store.FailJob(failCtx, jobID, s.now().UTC())
	cancel()
	s.reportFatal(lifecycleErr)
}

func (s *Service) reportFatal(err error) {
	s.fatalOnce.Do(func() {
		s.mu.Lock()
		s.stopping = true
		s.mu.Unlock()
		s.cancel()
		s.fatalCh <- err
	})
}

// Fatal reports a lifecycle failure that requires fail-closed API shutdown.
func (s *Service) Fatal() <-chan error {
	return s.fatalCh
}

// BeginShutdown stops admitting and launching new mock jobs.
func (s *Service) BeginShutdown() {
	s.mu.Lock()
	s.stopping = true
	s.mu.Unlock()
}

// Shutdown cancels mock goroutines, waits up to ctx, and reconciles remaining
// nonterminal rows in PostgreSQL.
func (s *Service) Shutdown(ctx context.Context) error {
	s.BeginShutdown()
	s.cancel()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	return s.store.ReconcileShutdown(ctx, s.now().UTC())
}
