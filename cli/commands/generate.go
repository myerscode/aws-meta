package commands

import (
	"context"
	"fmt"

	"github.com/myerscode/aws-meta/cli/internal/capabilities"
	"github.com/myerscode/aws-meta/cli/internal/generate"
	"github.com/myerscode/aws-meta/cli/internal/github"
	"github.com/myerscode/aws-meta/cli/internal/util"
	"github.com/spf13/cobra"
)

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Generate AWS metadata files.",
	Run: func(cmd *cobra.Command, args []string) {
		outputDir, err := cmd.Flags().GetString("output")
		if err != nil {
			util.PrintErrorAndExit(err)
		}

		skipCapabilities, err := cmd.Flags().GetBool("skip-capabilities")
		if err != nil {
			util.PrintErrorAndExit(err)
		}
		allowDrop, err := cmd.Flags().GetBool("allow-drop")
		if err != nil {
			util.PrintErrorAndExit(err)
		}

		botoRepo := github.Repo{
			Config: github.Config{
				Owner:    "boto",
				RepoName: "botocore",
			},
			Client: github.NewGitHubClient(""),
		}

		botocore := generate.Botocore{Repo: botoRepo, OutputDir: outputDir}

		tags, err := botocore.Repo.FetchTags(1)
		if err != nil {
			util.PrintErrorAndExit(err)
		}

		for _, tag := range tags {
			util.LogInfo(fmt.Sprintf("Processing tag: %s", tag.Name))

			// Download all needed data in a single tarball request instead
			// of making 300+ individual API calls per tag
			util.LogInfo(fmt.Sprintf("Downloading tarball for tag: %s", tag.Name))
			files, err := botocore.DownloadTagData(tag)
			if err != nil {
				util.PrintErrorAndExit(err)
			}

			util.LogInfo(fmt.Sprintf("Generating Partition List for Tag: %s", tag.Name))
			partitions := botocore.GeneratePartitionList(tag, files)

			util.LogInfo(fmt.Sprintf("Generating Service List for Tag: %s", tag.Name))
			services := botocore.GenerateServiceList(tag, files)

			util.LogInfo(fmt.Sprintf("Generating Region Service List for Tag: %s", tag.Name))
			endpoints := botocore.GenerateRegionServicesList(tag, files)

			if skipCapabilities {
				util.LogInfo("Skipping the capabilities catalog")
				continue
			}

			util.LogInfo("Generating the merged catalog from botocore and the Builder Center capabilities")
			catalog := generate.Catalog{OutputDir: outputDir, Client: capabilities.NewClient(), AllowDrop: allowDrop}
			if err := catalog.Generate(context.Background(), tag.Name, partitions, services, endpoints); err != nil {
				util.PrintErrorAndExit(err)
			}
		}
	},
}

func init() {
	rootCmd.AddCommand(generateCmd)
	generateCmd.Flags().StringP("output", "o", ".", "directory the generated pkg/data files are written beneath (the repository root)")
	generateCmd.Flags().Bool("allow-drop", false, "accept a fall in catalog counts or a vanished region (a removal known to be real)")
	generateCmd.Flags().Bool("skip-capabilities", false, "skip the Builder Center crawl and leave the merged catalog as it is")
}
