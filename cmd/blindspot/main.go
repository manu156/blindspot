package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/manu/blindspot/internal/pipeline"
	"github.com/manu/blindspot/internal/web"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "blindspot",
	Short: "Developer comprehension engine — verified business flow maps",
	Long: `Blindspot translates complex Go functions into interactive,
formally verified maps of business execution flows.

It combines symbolic execution (SSA + Z3) with formal CFG construction
to visualize every feasible path through your code.`,
}

var analyzeCmd = &cobra.Command{
	Use:     "analyze",
	Short:   "Analyze a Go function's execution paths",
	Example: "  blindspot analyze --file handler.go --func ProcessOrder",
	RunE: func(cmd *cobra.Command, args []string) error {
		file, _ := cmd.Flags().GetString("file")
		funcName, _ := cmd.Flags().GetString("func")
		output, _ := cmd.Flags().GetString("output")
		model, _ := cmd.Flags().GetString("model")
		d1, _ := cmd.Flags().GetBool("disable-llm")
		d2, _ := cmd.Flags().GetBool("disable_llm")
		d3, _ := cmd.Flags().GetBool("skip-llm")
		disableLLM := d1 || d2 || d3

		skipSMT, _ := cmd.Flags().GetBool("skip-smt")
		serve, _ := cmd.Flags().GetBool("serve")
		port, _ := cmd.Flags().GetInt("port")

		ctx := context.Background()
		result, err := pipeline.Run(ctx, pipeline.Options{
			FilePath:    file,
			FuncName:    funcName,
			Model:       model,
			SkipLLM:     disableLLM,
			SkipSMT:     skipSMT,
			ProjectRoot: ".",
		})
		if err != nil {
			return err
		}

		jsonData, err := result.ToJSON()
		if err != nil {
			return fmt.Errorf("failed to serialize result: %w", err)
		}

		if output != "" {
			if err := os.WriteFile(output, jsonData, 0644); err != nil {
				return fmt.Errorf("failed to write output: %w", err)
			}
			fmt.Printf("\n📄 Results written to %s\n", output)
		} else if !serve {
			fmt.Println(string(jsonData))
		}

		if serve {
			return web.Serve(port, jsonData)
		}

		return nil
	},
}

var serveCmd = &cobra.Command{
	Use:     "serve",
	Short:   "Launch the interactive web visualizer",
	Example: "  blindspot serve --data analysis.json --port 8585",
	RunE: func(cmd *cobra.Command, args []string) error {
		dataFile, _ := cmd.Flags().GetString("data")
		port, _ := cmd.Flags().GetInt("port")

		data, err := os.ReadFile(dataFile)
		if err != nil {
			return fmt.Errorf("failed to read data file: %w", err)
		}

		// Validate JSON
		var raw json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			return fmt.Errorf("invalid JSON in data file: %w", err)
		}

		return web.Serve(port, raw)
	},
}

func init() {
	analyzeCmd.Flags().StringP("file", "f", "", "Go source file to analyze (required)")
	analyzeCmd.Flags().String("func", "", "Function name to analyze (required)")
	analyzeCmd.Flags().StringP("output", "o", "", "Output JSON file path (default: stdout)")
	analyzeCmd.Flags().StringP("model", "m", "deepseek/deepseek-v4.1-flash-1017", "LLM model to use on OpenRouter")
	analyzeCmd.Flags().Bool("disable-llm", false, "Disable LLM and generate 100% deterministic compiler CFG tree")
	analyzeCmd.Flags().Bool("disable_llm", false, "Alias for --disable-llm")
	analyzeCmd.Flags().Bool("skip-llm", false, "Alias for --disable-llm")
	analyzeCmd.Flags().Bool("skip-smt", false, "Skip Z3 SMT pruning")
	analyzeCmd.Flags().BoolP("serve", "s", false, "Start interactive web visualizer immediately after analysis")
	analyzeCmd.Flags().IntP("port", "p", 8585, "Port for web visualizer (when --serve is used)")
	analyzeCmd.MarkFlagRequired("file")
	analyzeCmd.MarkFlagRequired("func")

	serveCmd.Flags().String("data", "blindspot-analysis.json", "Path to analysis JSON file")
	serveCmd.Flags().IntP("port", "p", 8585, "Port for the web visualizer")

	rootCmd.AddCommand(analyzeCmd)
	rootCmd.AddCommand(serveCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
