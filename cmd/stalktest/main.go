package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"mountstore/internal/stalker"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	mode := os.Args[1]
	switch mode {
	case "ml":
		if len(os.Args) < 4 {
			fmt.Println("usage: stalktest ml <id> <zone>")
			return
		}
		result := stalker.ScrapeStalkML(ctx, os.Args[2], os.Args[3])
		out, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(out))
	case "ff":
		if len(os.Args) < 3 {
			fmt.Println("usage: stalktest ff <uid>")
			return
		}
		result := stalker.ScrapeFFStalk(ctx, os.Args[2])
		out, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(out))
	}
}
