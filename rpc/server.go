package rpc

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/core"
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

// ChainReader is the subset of Blockchain the RPC layer needs.
type ChainReader interface {
	Head() *core.Block
	GetBlock(hash [32]byte) (*core.Block, error)
	GetHeaderByNumber(number uint64) (*core.BlockHeader, error)
	CurrentState() *core.State
}

// TxSubmitter accepts external transactions.
type TxSubmitter interface {
	SubmitTx(tx *core.Transaction) error
}

// Request is a JSON-RPC 2.0 request object.
type Request struct {
	JSONRPC string            `json:"jsonrpc"`
	Method  string            `json:"method"`
	Params  []json.RawMessage `json:"params"`
	ID      interface{}       `json:"id"`
}

// Response is a JSON-RPC 2.0 response object.
type Response struct {
	JSONRPC string      `json:"jsonrpc"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
	ID      interface{} `json:"id"`
}

// RPCError is the JSON-RPC error sub-object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Server serves JSON-RPC over HTTP at /rpc.
type Server struct {
	chain     ChainReader
	submitter TxSubmitter
	log       zerolog.Logger
	httpSrv   *http.Server
}

// New creates an RPC Server listening on addr.
func New(chain ChainReader, submitter TxSubmitter, addr string, log zerolog.Logger) *Server {
	s := &Server{chain: chain, submitter: submitter, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", s.handle)
	s.httpSrv = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	return s
}

// Start begins serving in the background and stops when ctx is cancelled.
func (s *Server) Start(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		s.httpSrv.Shutdown(shutCtx) //nolint:errcheck
	}()
	go func() {
		s.log.Info().Str("addr", s.httpSrv.Addr).Msg("RPC listening")
		if err := s.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.log.Error().Err(err).Msg("RPC server error")
		}
	}()
	return nil
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeResp(w, Response{JSONRPC: "2.0", Error: &RPCError{-32700, "parse error"}})
		return
	}

	resp := Response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "eth_blockNumber":
		resp.Result = fmt.Sprintf("0x%x", s.chain.Head().Header.Number)
	case "eth_getBlock":
		resp.Result, resp.Error = s.getBlock(req.Params)
	case "eth_getBalance":
		resp.Result, resp.Error = s.getBalance(req.Params)
	case "eth_sendTransaction":
		resp.Result, resp.Error = s.sendTransaction(req.Params)
	default:
		resp.Error = &RPCError{-32601, "method not found: " + req.Method}
	}
	writeResp(w, resp)
}

func (s *Server) getBlock(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) < 1 {
		return nil, &RPCError{-32602, "missing block hash"}
	}
	var hashStr string
	if err := json.Unmarshal(params[0], &hashStr); err != nil {
		return nil, &RPCError{-32602, "invalid param"}
	}
	hash, err := ethcrypto.HexToHash(hashStr)
	if err != nil {
		return nil, &RPCError{-32602, "invalid hash: " + err.Error()}
	}
	blk, err := s.chain.GetBlock(hash)
	if err != nil {
		return nil, &RPCError{-32000, "block not found"}
	}
	return blockToMap(blk), nil
}

func (s *Server) getBalance(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) < 1 {
		return nil, &RPCError{-32602, "missing address"}
	}
	var addrStr string
	if err := json.Unmarshal(params[0], &addrStr); err != nil {
		return nil, &RPCError{-32602, "invalid param"}
	}
	addr, err := ethcrypto.HexToAddress(addrStr)
	if err != nil {
		return nil, &RPCError{-32602, "invalid address: " + err.Error()}
	}
	bal := s.chain.CurrentState().GetBalance(addr)
	return fmt.Sprintf("0x%x", bal), nil
}

// txInput is the JSON shape accepted by eth_sendTransaction.
// From/To are 0x-prefixed hex addresses; PubKey and Signature are hex-encoded bytes.
type txInput struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Value     uint64 `json:"value"`
	Nonce     uint64 `json:"nonce"`
	Data      []byte `json:"data"`
	PubKey    string `json:"pubKey"`    // hex-encoded ed25519 public key
	Signature string `json:"signature"` // hex-encoded signature
}

func (s *Server) sendTransaction(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) < 1 {
		return nil, &RPCError{-32602, "missing tx object"}
	}
	var in txInput
	if err := json.Unmarshal(params[0], &in); err != nil {
		return nil, &RPCError{-32602, "invalid tx: " + err.Error()}
	}
	from, err := ethcrypto.HexToAddress(in.From)
	if err != nil {
		return nil, &RPCError{-32602, "invalid from: " + err.Error()}
	}
	to, err := ethcrypto.HexToAddress(in.To)
	if err != nil {
		return nil, &RPCError{-32602, "invalid to: " + err.Error()}
	}
	pubKeyBytes, err := hex.DecodeString(strings.TrimPrefix(in.PubKey, "0x"))
	if err != nil {
		return nil, &RPCError{-32602, "invalid pubKey: " + err.Error()}
	}
	sigBytes, err := hex.DecodeString(strings.TrimPrefix(in.Signature, "0x"))
	if err != nil {
		return nil, &RPCError{-32602, "invalid signature: " + err.Error()}
	}
	tx := core.NewTransaction(from, to, in.Value, in.Nonce, in.Data)
	tx.SenderPubKey = pubKeyBytes
	tx.Signature = sigBytes
	if err := s.submitter.SubmitTx(tx); err != nil {
		return nil, &RPCError{-32000, err.Error()}
	}
	return ethcrypto.HashToHex(tx.Hash), nil
}

func writeResp(w http.ResponseWriter, resp Response) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp) //nolint:errcheck
}

func blockToMap(b *core.Block) map[string]interface{} {
	txHashes := make([]string, len(b.Transactions))
	for i, tx := range b.Transactions {
		txHashes[i] = ethcrypto.HashToHex(tx.Hash)
	}
	return map[string]interface{}{
		"number":     fmt.Sprintf("0x%x", b.Header.Number),
		"hash":       ethcrypto.HashToHex(b.Hash),
		"parentHash": ethcrypto.HashToHex(b.Header.ParentHash),
		"stateRoot":  ethcrypto.HashToHex(b.Header.StateRoot),
		"txRoot":     ethcrypto.HashToHex(b.Header.TxRoot),
		"difficulty": b.Header.Difficulty,
		"timestamp":  b.Header.Timestamp,
		"nonce":      b.Header.Nonce,
		"miner":      ethcrypto.AddressToHex(b.Header.Miner),
		"txs":        txHashes,
	}
}
