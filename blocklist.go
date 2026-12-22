package main

import (
	"os"
	"strings"
	"sync"
	"time"
)

// blockList — yerel kara liste (kural.txt).
// Satır başına bir alan adı. Destek:
//   - example.com        → kendisi ve tüm alt alan adları (a.example.com)
//   - *.example.com      → aynı (yıldız kabul edilir)
//   - ||example.com^     → AdGuard/reklam listesi biçimi
//   - 0.0.0.0 example.com → hosts biçimi (ilk sütun algılanır)
//   - # veya ! ile başlayan satırlar yorum
type blockList struct {
	mu      sync.RWMutex
	path    string
	rules   map[string]struct{}
	modTime time.Time
	size    int64
	lastChk time.Time
}

func newBlockList(path string) *blockList {
	b := &blockList{path: path}
	b.reloadIfChanged()
	return b
}

// reloadIfChanged: dosya değiştiyse (en fazla 3 sn'de bir denetler) yeniden yükler.
func (b *blockList) reloadIfChanged() {
	b.mu.Lock()
	now := time.Now()
	if !b.lastChk.IsZero() && now.Sub(b.lastChk) < 3*time.Second {
		b.mu.Unlock()
		return
	}
	b.lastChk = now
	b.mu.Unlock()
	b.reload()
}

// forceReload: bekleme süresini atla (dosya uygulama içinden yazıldığında).
func (b *blockList) forceReload() {
	b.mu.Lock()
	b.lastChk = time.Now()
	b.modTime = time.Time{}
	b.size = 0
	b.mu.Unlock()
	b.reload()
}

func (b *blockList) reload() {
	st, err := os.Stat(b.path)
	if err != nil {
		b.mu.Lock()
		if len(b.rules) > 0 {
			b.rules = nil
			b.modTime = time.Time{}
			b.size = 0
		}
		b.mu.Unlock()
		return
	}
	b.mu.RLock()
	same := st.ModTime().Equal(b.modTime) && st.Size() == b.size
	b.mu.RUnlock()
	if same {
		return
	}
	data, err := os.ReadFile(b.path)
	if err != nil {
		return
	}
	rulesList := parseBlockRules(string(data))
	ruleSet := make(map[string]struct{}, len(rulesList))
	for _, r := range rulesList {
		ruleSet[r] = struct{}{}
	}
	b.mu.Lock()
	b.rules = ruleSet
	b.modTime = st.ModTime()
	b.size = st.Size()
	b.mu.Unlock()
}

func parseBlockRules(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		if i := strings.Index(line, "#"); i > 0 {
			line = strings.TrimSpace(line[:i])
		}
		if i := strings.Index(line, "$"); i > 0 { // adblock seçenekleri: ||x^$third-party
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		d := fields[len(fields)-1] // hosts biçiminde son sütun alan adı
		if len(fields) > 1 && !looksLikeDomain(fields[len(fields)-1]) && looksLikeDomain(fields[0]) {
			d = fields[0]
		}
		d = strings.TrimPrefix(d, "@@")
		d = strings.TrimPrefix(d, "||")
		d = strings.TrimPrefix(d, "|")
		d = strings.TrimSuffix(d, "^")
		d = strings.TrimSuffix(d, "|")
		d = strings.TrimPrefix(d, "*.")
		d = strings.TrimSuffix(d, ".")
		d = strings.ToLower(strings.TrimSpace(d))
		if !looksLikeDomain(d) || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

func looksLikeDomain(s string) bool {
	if s == "" || len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_') {
			return false
		}
	}
	return !strings.HasPrefix(s, ".") && !strings.HasSuffix(s, ".")
}

// matches: name bu listede (kendisi ya da alt alan adı olarak) var mı?
// O(etiket sayısı): büyük listelerde de sabit sürede çalışır.
func (b *blockList) matches(name string) bool {
	name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	if name == "" {
		return false
	}
	b.reloadIfChanged()
	b.mu.RLock()
	defer b.mu.RUnlock()
	if len(b.rules) == 0 {
		return false
	}
	for cur := name; ; {
		if _, ok := b.rules[cur]; ok {
			return true
		}
		dot := strings.IndexByte(cur, '.')
		if dot < 0 || dot+1 >= len(cur) {
			return false
		}
		cur = cur[dot+1:]
	}
}

// count: yüklü kural sayısı.
func (b *blockList) count() int {
	b.reloadIfChanged()
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.rules)
}

// removeDomainFromText: kural metninden belirtilen alan adına karşılık gelen satırları çıkarır.
// Yorum satırları ve diğer kurallar aynen korunur.
func removeDomainFromText(text, target string) (string, bool) {
	parsed := parseBlockRules(target)
	if len(parsed) == 0 {
		return text, false
	}
	want := parsed[0]
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	removed := false
	for _, line := range lines {
		rules := parseBlockRules(line)
		if len(rules) == 1 && rules[0] == want {
			removed = true
			continue
		}
		out = append(out, line)
	}
	if !removed {
		return text, false
	}
	return strings.Join(out, "\n"), true
}
