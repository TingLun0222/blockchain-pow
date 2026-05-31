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
		With().Timestamp().Str("node", "light").Logger()

	cfg := config.FromEnv(config.DefaultConfig())
	cfg.NodeType = "light"

	n, err := node.NewLight(cfg, log)
	if err != nil {
		log.Fatal().Err(err).Msg("init light node")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := n.Start(ctx); err != nil {
		log.Fatal().Err(err).Msg("start light node")
	}

	<-ctx.Done()
	log.Info().Msg("shutting down")
	n.Wait()
}
