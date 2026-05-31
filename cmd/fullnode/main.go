package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/config"
	"github.com/bc-pow/eth-pow/node"
)

func main() {
	log := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr}).
		With().Timestamp().Str("node", "full").Logger()

	cfg := config.FromEnv(config.DefaultConfig())
	cfg.NodeType = "full"

	n, err := node.NewFull(cfg, log)
	if err != nil {
		log.Fatal().Err(err).Msg("init full node")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := n.Start(ctx); err != nil {
		log.Fatal().Err(err).Msg("start full node")
	}

	<-ctx.Done()
	log.Info().Msg("shutting down")
	n.Wait()
}
