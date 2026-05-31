package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/config"
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
	"github.com/bc-pow/eth-pow/node"
)

func main() {
	log := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr}).
		With().Timestamp().Str("node", "miner").Logger()

	cfg := config.FromEnv(config.DefaultConfig())
	cfg.NodeType = "miner"

	// Derive a stable miner address from a fixed seed key for demo purposes.
	// In production this would be loaded from a keystore.
	_, priv, err := ethcrypto.GenerateKey()
	if err != nil {
		log.Fatal().Err(err).Msg("generate miner key")
	}
	cfg.MinerAddr = ethcrypto.PrivKeyToAddress(priv)
	log.Info().Str("coinbase", ethcrypto.AddressToHex(cfg.MinerAddr)).Msg("miner address set")

	n, err := node.NewMiner(cfg, log)
	if err != nil {
		log.Fatal().Err(err).Msg("init miner node")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := n.Start(ctx); err != nil {
		log.Fatal().Err(err).Msg("start miner node")
	}

	<-ctx.Done()
	log.Info().Msg("shutting down")
	n.Wait()
}
