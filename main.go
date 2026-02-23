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
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("Usage: supacha <YouTube-URL>")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	videoID, err := extractVideoID(os.Args[1])
	if err != nil {
		return err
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
		return err
	}
	fmt.Fprintf(os.Stderr, "  (continuation: %s)\n", initial.ContinuationMethod)

	rateDate := initial.PublishDate
	if rateDate == "" {
		rateDate = time.Now().Format("2006-01-02")
	}
	fmt.Fprintf(os.Stderr, "Fetching exchange rates (%s)...\n", rateDate)
	rates, ratesErr := fetchJPYRates(ctx, client, rateDate)
	if ratesErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v (ranking will not include JPY conversion)\n", ratesErr)
		rates = DefaultExchangeRates()
	}

	fmt.Fprint(os.Stderr, "Fetching chat replay...")
	superChats, skipped, err := fetchAllSuperChats(ctx, client, initial, func(total int) {
		fmt.Fprintf(os.Stderr, "\rFetching chat replay... (%d messages processed)", total)
	})
	fmt.Fprintln(os.Stderr)
	if skipped > 0 {
		fmt.Fprintf(os.Stderr, "Warning: %d chat messages could not be parsed and were skipped\n", skipped)
	}
	partialData := false
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		partialData = true
	}

	if len(superChats) == 0 {
		fmt.Fprintln(os.Stderr, "No super chats found.")
		return nil
	}

	warnUnknownCurrencies(os.Stderr, superChats, rates)
	if partialData {
		fmt.Fprintln(os.Stderr, "Warning: results below are based on partial data")
	}
	printRanking(os.Stdout, superChats, rates)
	printSummary(os.Stdout, superChats, rates)
	return nil
}
