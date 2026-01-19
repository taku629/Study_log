package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DataDir string
	Port    string
}

func loadConfig() Config {
	dataDir := os.Getenv("DATA_DIR")
	if strings.TrimSpace(dataDir) == "" {
		dataDir = "." // ローカル実行ならカレント
	}
	port := os.Getenv("PORT")
	if strings.TrimSpace(port) == "" {
		port = "8080" // ローカルデフォルト
	}
	return Config{DataDir: dataDir, Port: port}
}

type Block struct {
	Index     int    `json:"index"`
	Timestamp string `json:"timestamp"` // UTC RFC3339
	Data      string `json:"data"`
	PrevHash  string `json:"prev_hash"`
	Hash      string `json:"hash"`
}

func calcHash(b Block) string {
	s := strconv.Itoa(b.Index) + "|" + b.Timestamp + "|" + b.Data + "|" + b.PrevHash
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func genesis() Block {
	b := Block{
		Index:     0,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data:      "genesis",
		PrevHash:  "",
	}
	b.Hash = calcHash(b)
	return b
}

func newBlock(prev Block, data string) Block {
	b := Block{
		Index:     prev.Index + 1,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data:      data,
		PrevHash:  prev.Hash,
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

func verifyChain(chain []Block) error {
	if len(chain) == 0 {
		return errors.New("chain is empty")
	}
	if chain[0].Index != 0 {
		return errors.New("genesis index must be 0")
	}
	if calcHash(chain[0]) != chain[0].Hash {
		return errors.New("genesis hash mismatch")
	}
	for i := 1; i < len(chain); i++ {
		if !isValid(chain[i], chain[i-1]) {
			return fmt.Errorf("invalid at block index=%d", chain[i].Index)
		}
	}
	return nil
}

func chainPath(cfg Config) string {
	return filepath.Join(cfg.DataDir, "chain.json")
}

func ensureDir(path string) error {
	return os.MkdirAll(path, 0755)
}

func loadChain(cfg Config) ([]Block, error) {
	if err := ensureDir(cfg.DataDir); err != nil {
		return nil, err
	}

	fp := chainPath(cfg)
	_, err := os.Stat(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return []Block{genesis()}, nil
		}
		return nil, err
	}

	b, err := os.ReadFile(fp)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(b)) == "" {
		return []Block{genesis()}, nil
	}

	var chain []Block
	if err := json.Unmarshal(b, &chain); err != nil {
		return nil, err
	}
	if len(chain) == 0 {
		return []Block{genesis()}, nil
	}
	return chain, nil
}

func saveChain(cfg Config, chain []Block) error {
	if err := ensureDir(cfg.DataDir); err != nil {
		return err
	}
	b, err := json.MarshalIndent(chain, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(chainPath(cfg), b, 0644)
}

func head8(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

func nowJST() string {
	jst := time.FixedZone("JST", 9*60*60)
	return time.Now().In(jst).Format("2006-01-02 15:04:05")
}

type PageData struct {
	VerifyOK    bool
	VerifyError string
	Blocks      []Block
	Count       int
	NowJST      string
	DataFile    string
}

var tpl = template.Must(
	template.New("index").
		Funcs(template.FuncMap{
			"printShort": func(s string) string { return head8(s) + "..." },
		}).
		Parse(`
<!doctype html>
<html lang="ja">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>StudyChain - 学修ログ</title>
  <style>
    body { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; margin: 24px; }
    .card { border: 1px solid #ddd; border-radius: 12px; padding: 16px; margin-bottom: 16px; }
    input, textarea { width: 100%; padding: 10px; border: 1px solid #ccc; border-radius: 10px; }
    label { display:block; margin: 10px 0 6px; font-weight: 600; }
    button { padding: 10px 14px; border: 0; border-radius: 10px; cursor: pointer; }
    .row { display: grid; grid-template-columns: 1fr 160px; gap: 12px; }
    .muted { color: #666; font-size: 12px; }
    .ok { color: #0a7; font-weight: 800; }
    .ng { color: #c00; font-weight: 800; }
    .block { white-space: pre-wrap; }
    .top { display:flex; justify-content:space-between; align-items:baseline; gap:12px; flex-wrap:wrap; }
  </style>
</head>
<body>
  <div class="top">
    <h1>StudyChain（学習ログ）</h1>
    <div class="muted">現在時刻(JST): {{.NowJST}} / ブロック数: {{.Count}}（genesis含む）</div>
  </div>
  <div class="muted">保存先: <code>{{.DataFile}}</code></div>

  <div class="card">
    <h2>ログを追加</h2>
    <form method="POST" action="/add">
      <div class="row">
        <div>
          <label>科目 / テーマ</label>
          <input name="subject" placeholder="Go" required>
        </div>
        <div>
          <label>分</label>
          <input name="minutes" type="number" min="1" max="1440" placeholder="45" required>
        </div>
      </div>

      <label>メモ（任意）</label>
      <textarea name="note" rows="3" placeholder="何をやったか / URL / 気づき など"></textarea>

      <div style="margin-top:12px;">
        <button type="submit">追加する</button>
      </div>
    </form>
  </div>

  <div class="card">
    <h2>改ざんチェック</h2>
    {{if .VerifyOK}}
      <div class="ok">OK ✅ 改ざんなし</div>
    {{else}}
      <div class="ng">NG ❌ {{.VerifyError}}</div>
      <div class="muted">※ chain.json を手で書き換えるとここで検出されます</div>
    {{end}}
    <div style="margin-top:10px;">
      <form method="POST" action="/verify">
        <button type="submit">もう一度チェック</button>
      </form>
    </div>
  </div>

  <div class="card">
    <h2>ログ一覧</h2>
    <p class="muted">genesis(#0)は開始用のブロックなので、実質ログは #1 以降です。</p>

    {{range .Blocks}}
      <div class="card block">
#{{.Index}}
time(UTC): {{.Timestamp}}
data: {{.Data}}
prev: {{printShort .PrevHash}}
hash: {{printShort .Hash}}
      </div>
    {{end}}
  </div>
</body>
</html>
`),
)

func main() {
	cfg := loadConfig()

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		chain, err := loadChain(cfg)
		if err != nil {
			http.Error(w, "load error: "+err.Error(), http.StatusInternalServerError)
			return
		}

		vErr := verifyChain(chain)
		data := PageData{
			VerifyOK:    vErr == nil,
			VerifyError: "",
			Blocks:      chain,
			Count:       len(chain),
			NowJST:      nowJST(),
			DataFile:    chainPath(cfg),
		}
		if vErr != nil {
			data.VerifyError = vErr.Error()
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = tpl.Execute(w, data)
	})

	mux.HandleFunc("/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "parse error: "+err.Error(), http.StatusBadRequest)
			return
		}

		subject := strings.TrimSpace(r.FormValue("subject"))
		minutesStr := strings.TrimSpace(r.FormValue("minutes"))
		note := strings.TrimSpace(r.FormValue("note"))

		if subject == "" || minutesStr == "" {
			http.Error(w, "subject/minutes required", http.StatusBadRequest)
			return
		}

		minutes, err := strconv.Atoi(minutesStr)
		if err != nil || minutes <= 0 {
			http.Error(w, "minutes must be positive number", http.StatusBadRequest)
			return
		}

		chain, err := loadChain(cfg)
		if err != nil {
			http.Error(w, "load error: "+err.Error(), http.StatusInternalServerError)
			return
		}

		jst := time.FixedZone("JST", 9*60*60)
		date := time.Now().In(jst).Format("2006-01-02")
		data := fmt.Sprintf("date=%s; subject=%s; minutes=%d; note=%s", date, subject, minutes, note)

		prev := chain[len(chain)-1]
		nb := newBlock(prev, data)
		chain = append(chain, nb)

		if err := saveChain(cfg, chain); err != nil {
			http.Error(w, "save error: "+err.Error(), http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	mux.HandleFunc("/verify", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	addr := ":" + cfg.Port
	fmt.Println("StudyChain server running on port", cfg.Port)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Println("server error:", err)
	}
}
