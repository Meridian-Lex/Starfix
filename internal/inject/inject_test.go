package inject

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func put(t *testing.T, dir, name, body string, age time.Duration) string {
	t.Helper()
	path := filepath.ToSlash(filepath.Join(dir, name))
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPartsStayUnderTheCapAndLoseNothing(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("a rule with an accent é\n", 1500) + strings.Repeat("x", 20000) + "\n"
	m := Manifest{Parts: 20, Files: []string{put(t, dir, "rules.md", long, 0)}}
	var joined strings.Builder
	for n := 1; ; n++ {
		part := m.Part(n)
		if part == "" {
			break
		}
		if size := utf8.RuneCountInString(part); size > limit {
			t.Fatalf("part %d has %d characters", n, size)
		}
		body := part[strings.Index(part, "\n")+1 : strings.LastIndex(part, "\n=== end of")]
		joined.WriteString(body)
	}
	if !strings.HasSuffix(joined.String(), long) {
		t.Fatal("the parts do not add up to the file")
	}
}

func TestTheNewestOfASeriesBringsTheOnesItNames(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "handover-1.md", "first ruling", time.Hour)
	put(t, dir, "handover-2.md", "follows handover-1.md and handover-9.md", 0)
	put(t, dir, "handover-0.md", "unrelated", 2*time.Hour)
	m := Manifest{Parts: 2, Newest: []Newest{{Glob: dir + "/handover-*.md", Follow: `handover-[0-9]+\.md`}}}
	got := m.Part(1)
	if !strings.Contains(got, "first ruling") || strings.Contains(got, "unrelated") {
		t.Fatalf("wrong files:\n%s", got)
	}
}

func TestWhatCannotBeReadIsSaid(t *testing.T) {
	dir := t.TempDir()
	m := Manifest{Parts: 1, Files: []string{dir + "/gone.md"}, Newest: []Newest{{Glob: dir + "/today-*.md"}}}
	if got := m.Part(1); strings.Count(got, "MISSING") != 2 {
		t.Fatalf("want both named as missing:\n%s", got)
	}
	if got := Hook(dir+"/no-manifest.yml", 1); !strings.Contains(got, "injected NOTHING") {
		t.Fatalf("a missing manifest was silent: %q", got)
	}
	if got := Hook(dir+"/no-manifest.yml", 2); got != "" {
		t.Fatalf("said twice: %q", got)
	}
}

func TestTooMuchTextSaysSoInTheLastPart(t *testing.T) {
	m := Manifest{Parts: 2, Files: []string{put(t, t.TempDir(), "rules.md", strings.Repeat("line\n", 8000), 0)}}
	if got := m.Part(2); !strings.Contains(got, "OVERFLOW") {
		t.Fatalf("no warning:\n%.200s", got)
	}
	if m.Part(3) != "" {
		t.Fatal("a part beyond the registered ones")
	}
}
