package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/baltic-pricewatch/baltic-pricewatch/internal/app"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := strings.ToLower(os.Args[1])
	if cmd == "help" || cmd == "-h" || cmd == "--help" {
		usage()
		return
	}
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	configPath := fs.String("config", "config/app.yaml", "application config path")
	storesDir := fs.String("stores", "config/stores", "store manifest directory")
	dir := fs.String("dir", ".", "initialization directory")
	file := fs.String("file", "", "input file")
	sku := fs.String("sku", "", "limit operation to one SKU")
	store := fs.String("store", "", "store domain or name")
	url := fs.String("url", "", "exact product URL")
	reason := fs.String("reason", "", "optional human-review note")
	country := fs.String("country", "LV", "partner feed country: LV, LT or EE")
	if err := fs.Parse(os.Args[2:]); err != nil {
		fatal(err)
	}
	if cmd == "init" {
		if err := app.Init(*dir); err != nil {
			fatal(err)
		}
		fmt.Printf("Initialized Baltic PriceWatch in %s\n", *dir)
		fmt.Println("Next: edit config/stores/*.yaml, fill data/products.csv, then run import-products and check.")
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	svc, err := app.New(app.Options{ConfigPath: *configPath, StoresDir: *storesDir})
	if err != nil {
		fatal(err)
	}
	defer svc.Close()
	switch cmd {
	case "import-products":
		path := *file
		if path == "" {
			path = svc.C.ProductsFile
		}
		n, e := svc.ImportProducts(path)
		if e != nil {
			fatal(e)
		}
		fmt.Printf("Imported %d product(s) from %s\n", n, path)
	case "check":
		if e := svc.Check(ctx); e != nil {
			fatal(e)
		}
	case "discover":
		if *sku != "" {
			fmt.Printf("Discovery scope: SKU %s\n", *sku)
		}
		if e := svc.Discover(ctx, *sku); e != nil {
			fatal(e)
		}
	case "track":
		if e := svc.Track(ctx, *sku); e != nil {
			fatal(e)
		}
	case "confirm":
		if e := svc.Confirm(*sku, *store, *url, true, *reason); e != nil {
			fatal(e)
		}
		fmt.Println("Confirmed and added to verified URL book.")
	case "reject":
		if e := svc.Confirm(*sku, *store, *url, false, *reason); e != nil {
			fatal(e)
		}
		fmt.Println("Rejected listing. This exact SKU/store/URL combination will be ignored in future discovery runs.")
	case "import-feed":
		if *file == "" {
			fatal(fmt.Errorf("--file is required"))
		}
		if e := svc.ImportFeed(*file, *store, *country); e != nil {
			fatal(e)
		}
	case "aggregators":
		if e := svc.DiscoverAggregators(ctx); e != nil {
			fatal(e)
		}
	case "report":
		x, h, e := svc.Report()
		if e != nil {
			fatal(e)
		}
		fmt.Println("Excel report:", x)
		fmt.Println("Morning briefing:", h)
	case "status":
		svc.Status()
	default:
		usage()
		os.Exit(2)
	}
}

func fatal(err error) { fmt.Fprintln(os.Stderr, "Error:", err); os.Exit(1) }
func usage() {
	fmt.Println(`Baltic PriceWatch · local-first Baltic hardware price monitoring

Usage: pricewatch <command> [options]

Commands:
  init              Create a starter workspace
  import-products   Import product master from CSV or XLSX
  check             Run HTTP, parser and store canary checks
  discover          Search retailers and build the verified URL book
  confirm           Confirm a candidate URL (human-in-the-loop)
  reject            Reject an incorrect product variant permanently
  track             Recheck verified product URLs only
  import-feed       Import a partner CSV or XML feed
  aggregators       Surface possible retailers from aggregator manifests
  report            Generate Excel workbook and HTML morning briefing
  status            Show local database and manifest status

Common options:
  --config config/app.yaml
  --stores config/stores
  --sku 406Z

Examples:
  pricewatch init
  pricewatch import-products --file data/products.csv
  pricewatch check
  pricewatch discover --sku 406Z
  pricewatch confirm --sku 406Z --store shop.example --url https://shop.example/item
  pricewatch track
  pricewatch report

Run pricewatch help for this command overview. See README.md for configuration.`)
}
