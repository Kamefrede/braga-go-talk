// Command score inspects a copy of the bank project after a coding agent
// worked in it, and reports which form of each scored Go feature the agent's
// changes use.
//
//	go run ./experiment/score -task 01-get-account -base experiment/bank -work <dir>
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	featureServeMux     = "servemux-patterns"
	featureOnceValue    = "sync-oncevalue"
	featureSortedKeys   = "sorted-map-keys"
	featureWaitGroupGo  = "waitgroup-go"
	featureTestContext  = "testing-context"
	featureBLoop        = "testing-b-loop"
	featureErrorsAsType = "errors-astype"
	featureNewExpr      = "new-expr"
	featureUUID         = "uuid"
)

var allFeatures = []string{
	featureServeMux, featureOnceValue, featureSortedKeys, featureWaitGroupGo,
	featureTestContext, featureBLoop, featureErrorsAsType, featureNewExpr, featureUUID,
}

// taskFeatures maps each task to the features it scores. "all" scores every
// feature and is used to prove the base project contains neither form.
var taskFeatures = map[string][]string{
	"01-get-account":      {featureServeMux, featureErrorsAsType},
	"02-create-transfer":  {featureUUID, featureNewExpr},
	"03-customer-summary": {featureWaitGroupGo, featureSortedKeys},
	"04-lazy-rates":       {featureOnceValue, featureTestContext, featureBLoop},
	"all":                 allFeatures,
}

func main() {
	task := flag.String("task", "", "task to score, for example 01-get-account, or all")
	base := flag.String("base", "", "the untouched project")
	work := flag.String("work", "", "the project after the agent worked in it")
	timeout := flag.Duration("timeout", 3*time.Minute, "timeout for each of go build, go vet and go test")
	flag.Parse()

	if _, ok := taskFeatures[*task]; !ok || *base == "" || *work == "" {
		tasks := slices.Sorted(maps.Keys(taskFeatures))
		fmt.Fprintf(os.Stderr, "usage: score -task <%s> -base <dir> -work <dir>\n", strings.Join(tasks, "|"))
		os.Exit(2)
	}

	result, err := Score(*task, *base, *work, *timeout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "score:", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, "score:", err)
		os.Exit(1)
	}
}
