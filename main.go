package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: supacha <YouTube-URL>")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	videoID, err := extractVideoID(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	transport := &http.Transport{
		MaxIdleConns:        1,
		MaxIdleConnsPerHost: 1,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: transport}

	fmt.Fprintf(os.Stderr, "Fetching video page (ID: %s)...\n", videoID)
	initial, err := fetchInitialData(ctx, client, videoID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	rateDate := initial.PublishDate
	if rateDate == "" {
		rateDate = time.Now().Format("2006-01-02")
	}
	fmt.Fprintf(os.Stderr, "Fetching exchange rates (%s)...\n", rateDate)
	if err := fetchJPYRates(ctx, client, rateDate); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v (ranking will not include JPY conversion)\n", err)
	}

	fmt.Fprint(os.Stderr, "Fetching chat replay...")
	superChats, err := fetchAllSuperChats(ctx, client, os.Stderr, initial, func(total int) {
		fmt.Fprintf(os.Stderr, "\rFetching chat replay... (%d messages processed)", total)
	})
	fmt.Fprintln(os.Stderr)
	partialData := false
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		partialData = true
	}

	if len(superChats) == 0 {
		fmt.Fprintln(os.Stderr, "No super chats found.")
		return
	}

	warnUnknownCurrencies(os.Stderr, superChats)
	if partialData {
		fmt.Fprintln(os.Stderr, "Warning: results below are based on partial data")
	}
	printRanking(os.Stdout, superChats)
	printSummary(os.Stdout, superChats)
}
