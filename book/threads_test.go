package book

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func chapterIndexHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Path == "/" {
		fmt.Fprint(w, `<!doctype html><html><head><title>Index</title></head><body>
<article><h1>Index</h1><p>Some article content so readability can parse this page as a chapter with enough text to be meaningful.</p></article>
<nav><a href="/one">One</a><a href="/two">Two</a></nav>
</body></html>`)
		return
	}
	fmt.Fprint(w, `<!doctype html><html><head><title>Chapter</title></head><body>
<article><h1>Chapter</h1><p>Some article content so readability can parse this page as a chapter with enough text to be meaningful.</p></article>
</body></html>`)
}

func scrapeLocalChapters(base string, threads int) chapter {
	config0 := NewScrapeConfigQuiet()
	config0.Selector = "nav>a"
	config0.Threads = threads
	config1 := NewScrapeConfigQuiet()
	return NewChapterFromURL(base, "", []*ScrapeConfig{config0, config1}, 0, func(index int, name string) {})
}

func TestThreadsDownloadsChapters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(chapterIndexHandler))
	defer server.Close()

	for _, threads := range []int{-1, 1, 2} {
		t.Run(fmt.Sprintf("threads_%d", threads), func(t *testing.T) {
			c := scrapeLocalChapters(server.URL+"/", threads)
			if got := len(c.SubChapters()); got != 2 {
				t.Fatalf("got %d chapters, want 2", got)
			}
		})
	}
}

// --threads 0 used to deadlock on the unbuffered semaphore, and values
// below -1 panicked in make(chan). Both should fail instead of hanging.
func TestThreadsInvalidDoesNotDeadlock(t *testing.T) {
	if threads := os.Getenv("PAPEER_TEST_THREADS"); threads != "" {
		server := httptest.NewServer(http.HandlerFunc(chapterIndexHandler))
		defer server.Close()

		n, err := strconv.Atoi(threads)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid PAPEER_TEST_THREADS %q\n", threads)
			os.Exit(2)
		}
		scrapeLocalChapters(server.URL+"/", n)
		return
	}

	for _, threads := range []string{"0", "-2"} {
		t.Run("threads_"+threads, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestThreadsInvalidDoesNotDeadlock$")
			cmd.Env = append(os.Environ(), "PAPEER_TEST_THREADS="+threads)
			out, err := cmd.CombinedOutput()
			if ctx.Err() == context.DeadlineExceeded {
				t.Fatalf("scrape with threads %s deadlocked", threads)
			}
			if err == nil {
				t.Fatalf("scrape with threads %s succeeded, want an error\n%s", threads, out)
			}
			if !strings.Contains(string(out), "threads must be") {
				t.Fatalf("scrape with threads %s failed without a threads validation error:\n%s", threads, out)
			}
		})
	}
}
