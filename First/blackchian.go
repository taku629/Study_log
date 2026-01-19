package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"
)

type Block struct {
	Index     int
	Timestamp int64
	Data      string
	PrevHash  string
	Hash      string
}

func calcHash(b Block) string {
	s := strconv.Itoa(b.Index) + strconv.FormatInt(b.Timestamp, 10) + b.Data + b.PrevHash
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func newBlock(prev Block, data string) Block {
	b := Block{
		Index:     prev.Index + 1,
		Timestamp: time.Now().Unix(),
		Data:      data,
		PrevHash:  prev.Hash,
	}
	b.Hash = calcHash(b)
	return b
}

func genesis() Block {
	b := Block{
		Index:     0,
		Timestamp: time.Now().Unix(),
		Data:      "genesis",
		PrevHash:  "",
	}
	b.Hash = calcHash(b)
	return b
}

func isValid(newB, prevB Block) bool {
	if newB.Index != prevB.Index+1 {
		return false
	}
	if newB.PrevHash != prevB.Hash {
		return false
	}
	return calcHash(newB) == newB.Hash
}

func head8(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

func main() {
	chain := []Block{genesis()}

	chain = append(chain, newBlock(chain[len(chain)-1], "Hello, blockchain"))
	chain = append(chain, newBlock(chain[len(chain)-1], "Goで描いた"))

	// 改ざんデモ（解除するとvalid=falseになる）
	// chain[1].Data = "tampered!"

	for i := 1; i < len(chain); i++ {
		ok := isValid(chain[i], chain[i-1])
		fmt.Printf("Block %d valid=%v\n", chain[i].Index, ok)
	}

	fmt.Println("\n== Chain ==")
	for _, b := range chain {
		fmt.Printf(
			"#%d data=%q prev=%s...\n hash=%s...\n\n",
			b.Index, b.Data, head8(b.PrevHash), head8(b.Hash),
		)
	}
}
