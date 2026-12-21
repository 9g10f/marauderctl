package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"codeberg.org/9g10f/marauderctl/internal/cstructs"
	"codeberg.org/9g10f/marauderctl/internal/script"
	"github.com/spf13/cobra"
)

// The search command lets you use non-static servers for searching game-ids from keywords

func Search() *cobra.Command {
	var server string
	var outputStyle string // Default, JSON, Silent
	var limit int

	cmd := &cobra.Command{
		Use:           "search <text> [flags]",
		Short:         "Search for a game",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Check if 'output-style' is valid
			if strings.ToLower(outputStyle) != "default" && strings.ToLower(outputStyle) != "json" && strings.ToLower(outputStyle) != "silent" {
				return fmt.Errorf("Search: Invalid output type: '%v'", outputStyle)
			}

			results, err := script.Search(args[0], server, limit)
			if err != nil {
				return fmt.Errorf("Query: %v", err)
			}

			if outputStyle == "default" {
				for _, result := range results {
					fullScript, err := script.GetScript(cstructs.GameMeta{Game: result, Server: server})
					if err != nil {
						return fmt.Errorf("Query: %v", err)
					}

					vars := script.ParseGlobalScriptVariables(fullScript)

					// The default output type doesn't only print the game-ids
					// It prints the game-id, name and the description (if those environment variables are set by the script writer)

					name, ok := vars["name"]
					if ok {
						name = " | " + name
					}

					description, ok := vars["description"]
					if ok {
						description = " | " + description
					}

					fmt.Println(result + name + description)
				}
			} else if outputStyle == "json" {
				raw, err := json.Marshal(results)
				if err != nil {
					return errors.New("Search: Unable to parse results")
				}

				fmt.Println(string(raw))
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&server, "server", "s", DEFAULTSERVER(), "Server with install scripts")
	cmd.Flags().StringVarP(&outputStyle, "output-style", "o", "default", "Output style")
	cmd.Flags().IntVarP(&limit, "limit", "l", 0, "Limit of results")

	return cmd
}
