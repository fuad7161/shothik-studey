// Command worker runs background jobs: extraction, scoring, analytics, and emails.
//
// Planned River jobs (see TODO.md):
//   - split_pdf, extract_page        (ingest)
//   - publish_question (KaTeX render) (question)
//   - expire_attempts, score_attempt  (exam)
//   - after_submit, nightly_stats     (analytics)
//   - weekly_report                   (analytics)
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Info("worker started (no jobs registered yet)")
	<-ctx.Done()
	log.Info("worker stopped")
}
