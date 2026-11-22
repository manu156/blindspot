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
	Use:   "blindspot [path]",
	Short: "Developer comprehension engine — verified business flow maps",
	Long: `Blindspot translates Go projects and functions into interactive,
formally verified maps of business execution flows.

When run without arguments or with a directory path, Blindspot automatically
discovers and classifies all entry points (HTTP routes, CLI commands, public APIs,
and workers), verifies each path with Z3 SMT, and launches the interactive visualizer.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := "."
		if len(args) > 0 {
			dir = args[0]
		}

		skipSMT, _ := cmd.Flags().GetBool("skip-smt")
		noServe, _ := cmd.Flags().GetBool("no-serve")
		port, _ := cmd.Flags().GetInt("port")
		output, _ := cmd.Flags().GetString("output")
		category, _ := cmd.Flags().GetString("category")
		exposure, _ := cmd.Flags().GetString("exposure")
		mode, _ := cmd.Flags().GetString("mode")

		ctx := context.Background()

		res, err := pipeline.RunProject(ctx, pipeline.ProjectOptions{
			Dir:            dir,
			SkipSMT:        skipSMT,
			CategoryFilter: category,
			ExposureFilter: exposure,
			Mode:           mode,
		})
		if err != nil {
			return err
		}

		if output != "" {
			jsonData, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				return fmt.Errorf("failed to serialize project result: %w", err)
			}
			if err := os.WriteFile(output, jsonData, 0644); err != nil {
				return fmt.Errorf("failed to write output: %w", err)
			}
			fmt.Printf("\n📄 Project results written to %s\n", output)
		}

		if noServe {
			return nil
		}

		fmt.Printf("\n🚀 Launching Blindspot Project Hub on http://localhost:%d\n", port)
		fmt.Println("Press Ctrl+C to stop.")
		return web.ServeProject(port, res.Manifest, res.Analyses)
	},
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
		mode, _ := cmd.Flags().GetString("mode")
		exposureFilter, _ := cmd.Flags().GetString("exposure")

		ctx := context.Background()
		result, err := pipeline.Run(ctx, pipeline.Options{
			FilePath:       file,
			FuncName:       funcName,
			Model:          model,
			SkipLLM:        disableLLM,
			SkipSMT:        skipSMT,
			ProjectRoot:    ".",
			Mode:           mode,
			ExposureFilter: exposureFilter,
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

		// Detect if data file is a full project analysis (has manifest & entry points)
		var proj pipeline.ProjectResult
		if err := json.Unmarshal(data, &proj); err == nil && proj.Manifest != nil && len(proj.Manifest.EntryPoints) > 0 {
			fmt.Printf("\n🚀 Launching Blindspot Project Hub (%d entry points) on http://localhost:%d\n",
				len(proj.Manifest.EntryPoints), port)
			fmt.Println("Press Ctrl+C to stop.")
			return web.ServeProject(port, proj.Manifest, proj.Analyses)
		}

		return web.Serve(port, raw)
	},
}

func init() {
	rootCmd.Flags().IntP("port", "p", 8585, "Port for web visualizer")
	rootCmd.Flags().Bool("skip-smt", false, "Skip Z3 SMT pruning")
	rootCmd.Flags().Bool("no-serve", false, "Don't launch the web visualizer (print summary or save output)")
	rootCmd.Flags().StringP("output", "o", "", "Save project analysis to a JSON file")
	rootCmd.Flags().String("category", "all", "Filter entry points by category: 'routes', 'cli', 'worker', 'api', or 'all'")
	rootCmd.Flags().String("exposure", "all", "Filter reported issues by exposure: 'all', 'reachable', or 'unshielded'")
	rootCmd.Flags().String("mode", "app", "Analysis mode: 'app' (default) or 'library'")

	analyzeCmd.Flags().StringP("file", "f", "", "Go source file to analyze (required)")
	analyzeCmd.Flags().String("func", "", "Function name to analyze (required)")
	analyzeCmd.Flags().StringP("output", "o", "", "Output JSON file path (default: stdout)")
	analyzeCmd.Flags().StringP("model", "m", "deepseek/deepseek-v4.1-flash-1017", "LLM model to use on OpenRouter")
	analyzeCmd.Flags().Bool("disable-llm", false, "Disable LLM and generate 100% deterministic compiler CFG tree")
	analyzeCmd.Flags().Bool("disable_llm", false, "Alias for --disable-llm")
	analyzeCmd.Flags().Bool("skip-llm", false, "Alias for --disable-llm")
	analyzeCmd.Flags().Bool("skip-smt", false, "Skip Z3 SMT pruning")
	analyzeCmd.Flags().String("mode", "app", "Analysis mode: 'app' (default) or 'library'")
	analyzeCmd.Flags().String("exposure", "all", "Filter reported issues by exposure: 'all', 'reachable', or 'unshielded'")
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
