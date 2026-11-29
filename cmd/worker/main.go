package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/pauldruce/agent-native-go/internal/entities"
)

var Version = "dev"

func main() {
	versionFlag := flag.Bool("version", false, "Print worker version and exit")
	taskFlag := flag.String("task", "batch", "Worker task identifier")
	countFlag := flag.Int("count", 1, "Item count to process")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("worker version %s\n", Version)
		return
	}

	record := entities.Record{
		Operation: *taskFlag,
		Result:    *countFlag * 2,
	}

	fmt.Fprintf(os.Stdout, "worker (%s) processed task '%s': result=%d\n", Version, record.Operation, record.Result)
}
