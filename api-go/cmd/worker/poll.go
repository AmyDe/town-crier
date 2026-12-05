package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/appevents"
	"github.com/AmyDe/town-crier/api-go/internal/metrics"
	"github.com/AmyDe/town-crier/api-go/internal/planit"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/polling"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
)

// version is the build version sent in the PlanIt User-Agent. Set with
// -ldflags "-X main.version=<v>".
var version = "dev"

type pollRunnerAdapter struct {
	runner *polling.Runner
	tagger *tagging.Tagger
	logger *slog.Logger
}

func (a *pollRunnerAdapter) Run(ctx context.Context) error {
	res, err := a.runner.Run(ctx)
	if err != nil {
		return err
	}
	if !res.Acquired {
		a.logger.InfoContext(ctx, "poll run skipped: lease held")
		return nil
	}
	a.logger.InfoContext(ctx, "poll run completed",
		"pages", res.Pages, "callsToday", res.CallsToday, "stop", string(res.Stop),
		"health", string(res.Health.Level))
	return nil
}

func buildPoller(cfg platform.Config, pool *pgxpool.Pool, registry *metrics.Registry, st *stores, logger *slog.Logger) (*pollRunnerAdapter, error) {
	slots, err := parseDeltaSlots(cfg.PollingDeltaSlots)
	if err != nil {
		return nil, err
	}
	quietStart, err := appevents.ParseTimeOfDay(cfg.NotifyQuietStart)
	if err != nil {
		return nil, fmt.Errorf("parse NOTIFY_QUIET_START: %w", err)
	}
	quietEnd, err := appevents.ParseTimeOfDay(cfg.NotifyQuietEnd)
	if err != nil {
		return nil, fmt.Errorf("parse NOTIFY_QUIET_END: %w", err)
	}

	client, err := planit.NewClient(planit.Options{
		BaseURL: cfg.PlanItBaseURL,
		Metrics: registry,
		AreaID:  cfg.PollingAreaID,
		Version: version,
	})
	if err != nil {
		return nil, fmt.Errorf("build planit client: %w", err)
	}

	now := time.Now
	sw := polling.NewSwitch(polling.NewPostgresPollControlStore(pool), cfg.PollingEnabledDefault)
	pacer := polling.NewPacer(
		polling.NewPostgresPlanItCallStore(pool),
		polling.PacerConfig{
			DailyCap:   cfg.PollingDailyCallCap,
			HourlyCap:  cfg.PollingHourlyCallCap,
			MinSpacing: time.Duration(cfg.PollingMinRequestSpacingSeconds) * time.Second,
		},
		now, polling.SleepContext,
	).WithSwitch(sw)
	fetcher := polling.NewPacedWindowFetcher(pacer, client)

	decision, enqueuer, coalescer := buildNotifyFanOut(cfg, registry, pool, st, logger)
	enqueuer = enqueuer.WithMetrics(registry)
	decision = decision.WithMetrics(registry)
	dispatcher := appevents.NewDispatcher(
		appevents.NewPostgresStore(pool), st.app, decision, enqueuer, coalescer,
		appevents.Config{
			QuietStart:     quietStart,
			QuietEnd:       quietEnd,
			SurgeThreshold: cfg.NotifyEventSurgeThreshold,
			MaxAgeDays:     14,
		},
		now, logger,
	)
	if cfg.NotifyPushRecoveryEnabled {
		dispatcher = dispatcher.WithRecovery(coalescer)
	}
	var tagger *tagging.Tagger
	if cfg.TaggingEnabled {
		tagger, err = buildTagger(cfg, st, now, logger)
		if err != nil {
			return nil, err
		}
		dispatcher = dispatcher.WithTagger(tagger)
	}

	windows := polling.NewPostgresWindowStore(pool)
	events := polling.NewPostgresPollEventStore(pool)
	oracleStore := polling.NewPostgresOracleStore(pool)
	var members polling.MemberStore
	if cfg.PollingOracleEnabled {
		members = oracleStore
	}
	observer := polling.NewRunObserver(polling.NewPostgresDeltaSeenStore(pool), members, events, dispatcher, now, logger)
	reader := polling.NewWindowReader(
		fetcher, polling.NewPostgresIngester(pool), windows,
		polling.WindowReadConfig{FullReadMaxAge: time.Duration(cfg.PollingFullReadMaxAgeDays) * 24 * time.Hour},
		now, logger,
	).WithHooks(observer)

	deps := polling.RunnerDeps{
		Switch:   sw,
		Lease:    st.lease,
		State:    windows,
		Calls:    pacer,
		Reader:   reader,
		Counters: observer,
		Push:     coalescer,
		Dispatch: observer,
		Flusher:  dispatcher,
		Webhooks: webhooks.NewDrainer(st.webhook, webhooks.NewClient(now), st.profile,
			buildInstrumentedEmailSender(cfg, logger), logger, now),
		Health: polling.NewPostgresHealthStore(pool),
		Now:    now,
		Log:    logger,
	}
	if tagger != nil {
		deps.Tagging = tagger
	}
	if cfg.PollingOracleEnabled {
		deps.Oracle = polling.NewOracle(fetcher, oracleStore, oracleStore, events, now, logger)
	}

	return &pollRunnerAdapter{
		runner: polling.NewRunner(polling.RunnerConfig{
			Plan: polling.WindowPlanConfig{
				DeltaSlots:    slots,
				DeltaMaxPages: cfg.PollingDeltaMaxPages,
				DailyCap:      cfg.PollingDailyCallCap,
				DayAllowance:  cfg.PollingDayAllowance,
			},
			RunBudget:     time.Duration(cfg.PollingRunBudgetMinutes) * time.Minute,
			OracleEnabled: cfg.PollingOracleEnabled,
		}, deps),
		tagger: tagger,
		logger: logger,
	}, nil
}

// buildTagger is called only when TAGGING_ENABLED is set. The poll job runs one
// polling.Runner.Run per process, so the Tagger's request cap covers exactly
// one run.
func buildTagger(cfg platform.Config, st *stores, now func() time.Time, logger *slog.Logger) (*tagging.Tagger, error) {
	tagCfg := tagging.Config{
		Endpoint:        cfg.TaggingEndpoint,
		Deployment:      cfg.TaggingDeployment,
		ReasoningEffort: cfg.TaggingReasoningEffort,
	}
	client, err := tagging.NewManagedIdentityClient(tagCfg, cfg.AzureClientID)
	if err != nil {
		return nil, fmt.Errorf("build tagging client: %w", err)
	}
	return tagging.NewTagger(st.app, client, tagging.TaggerConfig{
		Deployment:   cfg.TaggingDeployment,
		MaxRequests:  cfg.TaggingMaxRequestsPerRun,
		BackfillDays: cfg.TaggingBackfillDays,
	}, now, logger), nil
}

func parseDeltaSlots(raw string) ([]polling.CivilTime, error) {
	var slots []polling.CivilTime
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		slot, err := polling.ParseCivilTime(part)
		if err != nil {
			return nil, fmt.Errorf("parse POLLING_DELTA_SLOTS: %w", err)
		}
		slots = append(slots, slot)
	}
	return slots, nil
}
