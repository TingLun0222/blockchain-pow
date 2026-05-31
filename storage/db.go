package storage

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"github.com/syndtr/goleveldb/leveldb/util"

	"github.com/bc-pow/eth-pow/core"
)

// DB wraps LevelDB and implements core.Store.
type DB struct {
	ldb *leveldb.DB
}

// Open opens (or creates) a LevelDB at path.
func Open(path string) (*DB, error) {
	ldb, err := leveldb.OpenFile(path, &opt.Options{})
	if err != nil {
		return nil, fmt.Errorf("leveldb open %s: %w", path, err)
	}
	return &DB{ldb: ldb}, nil
}

// Close closes the underlying LevelDB.
func (d *DB) Close() error {
	return d.ldb.Close()
}

// --- core.Store implementation ---

func (d *DB) GetBlock(hash [32]byte) (*core.Block, error) {
	key := blockKey(hash)
	data, err := d.ldb.Get([]byte(key), nil)
	if err != nil {
		return nil, fmt.Errorf("GetBlock %x: %w", hash[:4], err)
	}
	var blk core.Block
	if err := json.Unmarshal(data, &blk); err != nil {
		return nil, fmt.Errorf("unmarshal block: %w", err)
	}
	return &blk, nil
}

func (d *DB) PutBlock(blk *core.Block) error {
	data, err := json.Marshal(blk)
	if err != nil {
		return fmt.Errorf("marshal block: %w", err)
	}
	return d.ldb.Put([]byte(blockKey(blk.Hash)), data, nil)
}

func (d *DB) GetHeaderByNumber(number uint64) (*core.BlockHeader, error) {
	key := fmt.Sprintf("header:%d", number)
	data, err := d.ldb.Get([]byte(key), nil)
	if err != nil {
		return nil, fmt.Errorf("GetHeader %d: %w", number, err)
	}
	var hdr core.BlockHeader
	if err := json.Unmarshal(data, &hdr); err != nil {
		return nil, fmt.Errorf("unmarshal header: %w", err)
	}
	return &hdr, nil
}

func (d *DB) PutHeader(number uint64, hdr *core.BlockHeader) error {
	data, err := json.Marshal(hdr)
	if err != nil {
		return fmt.Errorf("marshal header: %w", err)
	}
	key := fmt.Sprintf("header:%d", number)
	return d.ldb.Put([]byte(key), data, nil)
}

func (d *DB) GetHead() ([32]byte, error) {
	data, err := d.ldb.Get([]byte("head"), nil)
	if err == leveldb.ErrNotFound {
		return [32]byte{}, nil
	}
	if err != nil {
		return [32]byte{}, fmt.Errorf("GetHead: %w", err)
	}
	var hash [32]byte
	n, err2 := hex.Decode(hash[:], data)
	if err2 != nil {
		return [32]byte{}, fmt.Errorf("decode head hash: %w", err2)
	}
	if n != 32 {
		return [32]byte{}, fmt.Errorf("decode head hash: expected 32 bytes, got %d", n)
	}
	return hash, nil
}

func (d *DB) SetHead(hash [32]byte) error {
	enc := make([]byte, 64)
	hex.Encode(enc, hash[:])
	return d.ldb.Put([]byte("head"), enc, nil)
}

func (d *DB) GetAccount(addr [20]byte) (*core.Account, error) {
	key := fmt.Sprintf("state:%x", addr)
	data, err := d.ldb.Get([]byte(key), nil)
	if err == leveldb.ErrNotFound {
		return &core.Account{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetAccount: %w", err)
	}
	var acc core.Account
	if err := json.Unmarshal(data, &acc); err != nil {
		return nil, fmt.Errorf("unmarshal account: %w", err)
	}
	return &acc, nil
}

func (d *DB) PutAccount(addr [20]byte, acc core.Account) error {
	data, err := json.Marshal(acc)
	if err != nil {
		return fmt.Errorf("marshal account: %w", err)
	}
	key := fmt.Sprintf("state:%x", addr)
	return d.ldb.Put([]byte(key), data, nil)
}

// CommitBlock atomically writes block, header, head pointer, and all account states.
func (d *DB) CommitBlock(block *core.Block, accounts map[[20]byte]core.Account) error {
	batch := new(leveldb.Batch)

	blockData, err := json.Marshal(block)
	if err != nil {
		return fmt.Errorf("marshal block: %w", err)
	}
	batch.Put([]byte(blockKey(block.Hash)), blockData)

	headerData, err := json.Marshal(&block.Header)
	if err != nil {
		return fmt.Errorf("marshal header: %w", err)
	}
	batch.Put([]byte(fmt.Sprintf("header:%d", block.Header.Number)), headerData)

	enc := make([]byte, 64)
	hex.Encode(enc, block.Hash[:])
	batch.Put([]byte("head"), enc)

	for addr, acc := range accounts {
		accData, err := json.Marshal(acc)
		if err != nil {
			return fmt.Errorf("marshal account %x: %w", addr, err)
		}
		batch.Put([]byte(fmt.Sprintf("state:%x", addr)), accData)
	}

	return d.ldb.Write(batch, nil)
}

// GetAllAccounts scans all persisted accounts from LevelDB.
func (d *DB) GetAllAccounts() (map[[20]byte]core.Account, error) {
	result := make(map[[20]byte]core.Account)
	iter := d.ldb.NewIterator(util.BytesPrefix([]byte("state:")), nil)
	defer iter.Release()
	for iter.Next() {
		addrHex := strings.TrimPrefix(string(iter.Key()), "state:")
		b, err := hex.DecodeString(addrHex)
		if err != nil || len(b) != 20 {
			continue
		}
		var addr [20]byte
		copy(addr[:], b)
		var acc core.Account
		if err := json.Unmarshal(iter.Value(), &acc); err != nil {
			return nil, fmt.Errorf("unmarshal account %x: %w", addr, err)
		}
		result[addr] = acc
	}
	return result, iter.Error()
}

// blockKey returns the LevelDB key for a block.
func blockKey(hash [32]byte) string {
	return "block:" + hex.EncodeToString(hash[:])
}
