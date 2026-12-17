package vtctld

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
	"github.com/spf13/cobra"
)

var (
	moveTablesOperationPollInterval   = time.Second
	moveTablesOperationTimeoutBuffer  = 30 * time.Second
	moveTablesOperationMinTimeout     = 5 * time.Minute
	moveTablesOperationDefaultTimeout = 10 * time.Minute
)

func MoveTablesCmd(ch *cmdutil.Helper) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "move-tables <command>",
		Short: "Manage MoveTables workflows",
	}

	cmd.AddCommand(MoveTablesListCmd(ch))
	cmd.AddCommand(MoveTablesCreateCmd(ch))
	cmd.AddCommand(MoveTablesShowCmd(ch))
	cmd.AddCommand(MoveTablesStatusCmd(ch))
	cmd.AddCommand(MoveTablesStartCmd(ch))
	cmd.AddCommand(MoveTablesStopCmd(ch))
	cmd.AddCommand(MoveTablesSwitchTrafficCmd(ch))
	cmd.AddCommand(MoveTablesReverseTrafficCmd(ch))
	cmd.AddCommand(MoveTablesCancelCmd(ch))
	cmd.AddCommand(MoveTablesCompleteCmd(ch))

	return cmd
}

func MoveTablesCreateCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow                     string
		targetKeyspace               string
		sourceKeyspace               string
		tables                       []string
		allTables                    bool
		autoStart                    bool
		stopAfterCopy                bool
		deferSecondaryKeys           bool
		onDDL                        string
		shardedAutoIncrementHandling string
		globalKeyspace               string
		sourceTimeZone               string
		tenantID                     string
		cells                        []string
		tabletTypes                  []string
		excludeTables                []string
		atomicCopy                   bool
	}

	cmd := &cobra.Command{
		Use:   "create <database> <branch>",
		Short: "Create a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Creating MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			req := &ps.MoveTablesCreateRequest{
				Organization:                 ch.Config.Organization,
				Database:                     database,
				Branch:                       branch,
				Workflow:                     flags.workflow,
				TargetKeyspace:               flags.targetKeyspace,
				SourceKeyspace:               flags.sourceKeyspace,
				Tables:                       flags.tables,
				OnDDL:                        flags.onDDL,
				ShardedAutoIncrementHandling: flags.shardedAutoIncrementHandling,
				GlobalKeyspace:               flags.globalKeyspace,
				SourceTimeZone:               flags.sourceTimeZone,
				TenantID:                     flags.tenantID,
				Cells:                        flags.cells,
				TabletTypes:                  flags.tabletTypes,
				ExcludeTables:                flags.excludeTables,
			}

			if cmd.Flags().Changed("all-tables") {
				req.AllTables = &flags.allTables
			}
			if cmd.Flags().Changed("stop-after-copy") {
				req.StopAfterCopy = &flags.stopAfterCopy
			}
			if cmd.Flags().Changed("auto-start") {
				req.AutoStart = &flags.autoStart
			}
			if cmd.Flags().Changed("defer-secondary-keys") {
				req.DeferSecondaryKeys = &flags.deferSecondaryKeys
			}
			if cmd.Flags().Changed("atomic-copy") {
				req.AtomicCopy = &flags.atomicCopy
			}

			operation, err := client.MoveTables.Create(ctx, req)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			data, err := waitForMoveTablesOperationResult(ctx, client, ch.Config.Organization, database, branch, operation.ID)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return printWorkflowJSON(ch.Printer, data, []workflowNextStep{
				moveTablesStatusStep(ch.Config.Organization, database, branch, flags.workflow, flags.targetKeyspace, "Monitor copy and replication progress"),
			})
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.Flags().StringVar(&flags.sourceKeyspace, "source-keyspace", "", "Source keyspace")
	cmd.Flags().StringSliceVar(&flags.tables, "tables", nil, "Tables to move (comma-separated)")
	cmd.Flags().BoolVar(&flags.allTables, "all-tables", false, "Move all tables from the source keyspace")
	cmd.Flags().BoolVar(&flags.autoStart, "auto-start", true, "Automatically start the workflow after creation")
	cmd.Flags().BoolVar(&flags.stopAfterCopy, "stop-after-copy", false, "Stop the workflow after the copy phase")
	cmd.Flags().BoolVar(&flags.deferSecondaryKeys, "defer-secondary-keys", true, "Defer secondary keys during the copy phase")
	cmd.Flags().StringVar(&flags.onDDL, "on-ddl", "", "DDL handling strategy (IGNORE, STOP, EXEC, EXEC_IGNORE)")
	cmd.Flags().StringVar(&flags.shardedAutoIncrementHandling, "sharded-auto-increment-handling", "", "Auto increment handling for sharded keyspaces. When the target uses sequences, pass --initialize-target-sequences on switch-traffic --tablet-types PRIMARY")
	cmd.Flags().StringVar(&flags.globalKeyspace, "global-keyspace", "", "Unsharded keyspace in which to create the backing sequence tables when --sharded-auto-increment-handling is REPLACE. See --initialize-target-sequences on switch-traffic")
	cmd.Flags().StringVar(&flags.sourceTimeZone, "source-time-zone", "", "Source time zone")
	cmd.Flags().StringVar(&flags.tenantID, "tenant-id", "", "Tenant ID")
	cmd.Flags().StringSliceVar(&flags.cells, "cells", nil, "Restrict source tablet selection to these cells (comma-separated). When omitted, all cells are used")
	// Omitted cells is the server all-cells default, so --all-cells sends no cells field.
	cmd.Flags().Bool("all-cells", false, "Select source tablets from all cells. This is the default when --cells is omitted")
	cmd.Flags().StringSliceVar(&flags.tabletTypes, "tablet-types", nil, "Tablet types to use for the workflow (comma-separated)")
	cmd.Flags().StringSliceVar(&flags.excludeTables, "exclude-tables", nil, "Tables to exclude from the move (comma-separated)")
	cmd.Flags().BoolVar(&flags.atomicCopy, "atomic-copy", false, "Use atomic copy for the workflow")

	cmd.MarkFlagRequired("workflow")        // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace") // nolint:errcheck
	cmd.MarkFlagRequired("source-keyspace") // nolint:errcheck
	cmd.MarkFlagsMutuallyExclusive("tables", "all-tables")
	cmd.MarkFlagsMutuallyExclusive("tables", "exclude-tables")
	cmd.MarkFlagsMutuallyExclusive("cells", "all-cells")

	return cmd
}

func MoveTablesListCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		targetKeyspace string
	}

	cmd := &cobra.Command{
		Use:     "list <database> <branch>",
		Short:   "List MoveTables workflows",
		Aliases: []string{"ls"},
		Args:    cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Fetching MoveTables workflows on %s\u2026",
					progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			operations, err := client.MoveTables.List(ctx, &ps.MoveTablesListRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				TargetKeyspace: flags.targetKeyspace,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}

			workflows := []json.RawMessage{}
			for _, id := range operations.IDs {
				result, err := waitForMoveTablesOperationResult(ctx, client, ch.Config.Organization, database, branch, id)
				if err != nil {
					return cmdutil.HandleError(err)
				}

				var listed struct {
					Workflows []json.RawMessage `json:"workflows"`
				}
				if err := json.Unmarshal(result, &listed); err != nil {
					return fmt.Errorf("unable to read workflows from vtctld operation %s: %w", id, err)
				}
				workflows = append(workflows, listed.Workflows...)
			}

			end()
			return printMoveTablesListJSON(ch.Printer, workflows, ch.Config.Organization, database, branch)
		},
	}

	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Filter by target keyspace (lists all keyspaces if omitted)")

	return cmd
}

func MoveTablesShowCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow       string
		targetKeyspace string
	}

	cmd := &cobra.Command{
		Use:   "show <database> <branch>",
		Short: "Show details of a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Fetching MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			data, err := client.MoveTables.Show(ctx, &ps.MoveTablesShowRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return printWorkflowJSON(ch.Printer, data, []workflowNextStep{
				moveTablesStatusStep(ch.Config.Organization, database, branch, flags.workflow, flags.targetKeyspace, "Check workflow copy and traffic state"),
			})
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.MarkFlagRequired("workflow")        // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace") // nolint:errcheck

	return cmd
}

func MoveTablesStatusCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow       string
		targetKeyspace string
	}

	cmd := &cobra.Command{
		Use:   "status <database> <branch>",
		Short: "Show the status of a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Fetching MoveTables workflow status for %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			data, err := client.MoveTables.Status(ctx, &ps.MoveTablesStatusRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return printWorkflowJSON(
				ch.Printer,
				data,
				moveTablesStatusNextSteps(data, ch.Config.Organization, database, branch, flags.workflow, flags.targetKeyspace),
			)
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.MarkFlagRequired("workflow")        // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace") // nolint:errcheck

	return cmd
}

func MoveTablesStartCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow       string
		targetKeyspace string
	}

	cmd := &cobra.Command{
		Use:   "start <database> <branch>",
		Short: "Start a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Starting MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			data, err := client.MoveTables.Start(ctx, &ps.MoveTablesStartRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return printWorkflowJSON(ch.Printer, data, []workflowNextStep{
				moveTablesStatusStep(ch.Config.Organization, database, branch, flags.workflow, flags.targetKeyspace, "Monitor copy and replication progress"),
			})
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.MarkFlagRequired("workflow")        // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace") // nolint:errcheck

	return cmd
}

func MoveTablesStopCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow       string
		targetKeyspace string
	}

	cmd := &cobra.Command{
		Use:   "stop <database> <branch>",
		Short: "Stop a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Stopping MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			data, err := client.MoveTables.Stop(ctx, &ps.MoveTablesStopRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
			})
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return printWorkflowJSON(ch.Printer, data, []workflowNextStep{
				moveTablesStatusStep(ch.Config.Organization, database, branch, flags.workflow, flags.targetKeyspace, "Confirm streams are stopped"),
			})
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.MarkFlagRequired("workflow")        // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace") // nolint:errcheck

	return cmd
}

func MoveTablesSwitchTrafficCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow                  string
		targetKeyspace            string
		tabletTypes               []string
		maxReplicationLagAllowed  int64
		dryRun                    bool
		initializeTargetSequences bool
	}

	cmd := &cobra.Command{
		Use:   "switch-traffic <database> <branch>",
		Short: "Switch traffic for a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Switching traffic for MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			req := &ps.MoveTablesSwitchTrafficRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
				TabletTypes:    flags.tabletTypes,
			}

			if cmd.Flags().Changed("dry-run") {
				req.DryRun = &flags.dryRun
			}
			if cmd.Flags().Changed("initialize-target-sequences") {
				req.InitializeTargetSequences = &flags.initializeTargetSequences
			}
			if cmd.Flags().Changed("max-replication-lag-allowed") {
				req.MaxReplicationLagAllowed = &flags.maxReplicationLagAllowed
			}

			operation, err := client.MoveTables.SwitchTraffic(ctx, req)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			data, err := waitForMoveTablesOperationResult(ctx, client, ch.Config.Organization, database, branch, operation.ID)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return printWorkflowJSON(ch.Printer, data, []workflowNextStep{
				moveTablesStatusStep(ch.Config.Organization, database, branch, flags.workflow, flags.targetKeyspace, "Confirm the new traffic state"),
			})
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.Flags().StringSliceVar(&flags.tabletTypes, "tablet-types", nil, "Tablet types to switch traffic for (comma-separated)")
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false, "Only show what would be done")
	cmd.Flags().BoolVar(&flags.initializeTargetSequences, "initialize-target-sequences", false, "Advance the target keyspace's sequences past the highest existing IDs when switching PRIMARY traffic. Needed when the target VSchema defines sequences (e.g. unsharded to sharded moves), otherwise new inserts can reuse existing IDs. No-op when none are defined")
	cmd.Flags().Int64Var(&flags.maxReplicationLagAllowed, "max-replication-lag-allowed", 0, "Maximum replication lag allowed in seconds")
	cmd.MarkFlagRequired("workflow")        // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace") // nolint:errcheck
	cmd.MarkFlagRequired("tablet-types")    // nolint:errcheck

	return cmd
}

func MoveTablesReverseTrafficCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow                 string
		targetKeyspace           string
		tabletTypes              []string
		maxReplicationLagAllowed int64
		dryRun                   bool
	}

	cmd := &cobra.Command{
		Use:   "reverse-traffic <database> <branch>",
		Short: "Reverse traffic for a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Reversing traffic for MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			req := &ps.MoveTablesReverseTrafficRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
				TabletTypes:    flags.tabletTypes,
			}

			if cmd.Flags().Changed("dry-run") {
				req.DryRun = &flags.dryRun
			}
			if cmd.Flags().Changed("max-replication-lag-allowed") {
				req.MaxReplicationLagAllowed = &flags.maxReplicationLagAllowed
			}

			operation, err := client.MoveTables.ReverseTraffic(ctx, req)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			data, err := waitForMoveTablesOperationResult(ctx, client, ch.Config.Organization, database, branch, operation.ID)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return printWorkflowJSON(ch.Printer, data, []workflowNextStep{
				moveTablesStatusStep(ch.Config.Organization, database, branch, flags.workflow, flags.targetKeyspace, "Confirm the new traffic state"),
			})
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.Flags().StringSliceVar(&flags.tabletTypes, "tablet-types", nil, "Tablet types to reverse traffic for (comma-separated)")
	cmd.Flags().Int64Var(&flags.maxReplicationLagAllowed, "max-replication-lag-allowed", 0, "Maximum replication lag allowed in seconds")
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false, "Only show what would be done")
	cmd.MarkFlagRequired("workflow")        // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace") // nolint:errcheck

	return cmd
}

func MoveTablesCancelCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow             string
		targetKeyspace       string
		keepData             bool
		keepRoutingRules     bool
		ignoreSourceKeyspace bool
	}

	cmd := &cobra.Command{
		Use:   "cancel <database> <branch>",
		Short: "Cancel a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Canceling MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			req := &ps.MoveTablesCancelRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
			}

			if cmd.Flags().Changed("keep-data") {
				req.KeepData = &flags.keepData
			}
			if cmd.Flags().Changed("keep-routing-rules") {
				req.KeepRoutingRules = &flags.keepRoutingRules
			}
			if cmd.Flags().Changed("ignore-source-keyspace") {
				req.IgnoreSourceKeyspace = &flags.ignoreSourceKeyspace
			}

			operation, err := client.MoveTables.Cancel(ctx, req)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			data, err := waitForMoveTablesOperationResult(ctx, client, ch.Config.Organization, database, branch, operation.ID)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			return ch.Printer.PrettyPrintJSON(data)
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.Flags().BoolVar(&flags.keepData, "keep-data", false, "Keep the data copied into the target keyspace instead of deleting it")
	cmd.Flags().BoolVar(&flags.keepRoutingRules, "keep-routing-rules", false, "Keep the routing rules")
	cmd.Flags().BoolVar(&flags.ignoreSourceKeyspace, "ignore-source-keyspace", false, "Cancel without touching the source keyspace. Only use this when the source keyspace has been deleted or is unavailable")
	cmd.MarkFlagRequired("workflow")           // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace")    // nolint:errcheck
	cmd.MarkFlagRequired("keep-data")          // nolint:errcheck
	cmd.MarkFlagRequired("keep-routing-rules") // nolint:errcheck

	return cmd
}

func MoveTablesCompleteCmd(ch *cmdutil.Helper) *cobra.Command {
	var flags struct {
		workflow             string
		targetKeyspace       string
		keepData             bool
		keepRoutingRules     bool
		renameTables         bool
		ignoreSourceKeyspace bool
		dryRun               bool
	}

	cmd := &cobra.Command{
		Use:   "complete <database> <branch>",
		Short: "Complete a MoveTables workflow",
		Args:  cmdutil.RequiredArgs("database", "branch"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			database, branch := args[0], args[1]

			client, err := ch.Client()
			if err != nil {
				return err
			}

			end := ch.Printer.PrintProgress(
				fmt.Sprintf("Completing MoveTables workflow %s on %s\u2026",
					printer.BoldBlue(flags.workflow), progressTarget(ch.Config.Organization, database, branch)))
			defer end()

			req := &ps.MoveTablesCompleteRequest{
				Organization:   ch.Config.Organization,
				Database:       database,
				Branch:         branch,
				Workflow:       flags.workflow,
				TargetKeyspace: flags.targetKeyspace,
			}

			if cmd.Flags().Changed("keep-data") {
				req.KeepData = &flags.keepData
			}
			if cmd.Flags().Changed("keep-routing-rules") {
				req.KeepRoutingRules = &flags.keepRoutingRules
			}
			if cmd.Flags().Changed("rename-tables") {
				req.RenameTables = &flags.renameTables
			}
			if cmd.Flags().Changed("ignore-source-keyspace") {
				req.IgnoreSourceKeyspace = &flags.ignoreSourceKeyspace
			}
			if cmd.Flags().Changed("dry-run") {
				req.DryRun = &flags.dryRun
			}

			operation, err := client.MoveTables.Complete(ctx, req)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			data, err := waitForMoveTablesOperationResult(ctx, client, ch.Config.Organization, database, branch, operation.ID)
			if err != nil {
				return cmdutil.HandleError(err)
			}

			end()
			if flags.dryRun {
				nextFlags := []string{
					fmt.Sprintf("--keep-data=%t", flags.keepData),
					fmt.Sprintf("--keep-routing-rules=%t", flags.keepRoutingRules),
				}
				if flags.renameTables {
					nextFlags = append(nextFlags, "--rename-tables")
				}
				if flags.ignoreSourceKeyspace {
					nextFlags = append(nextFlags, "--ignore-source-keyspace")
				}
				return printWorkflowJSON(ch.Printer, data, []workflowNextStep{{
					Command: moveTablesCommand(
						ch.Config.Organization,
						"complete",
						database,
						branch,
						flags.workflow,
						flags.targetKeyspace,
						nextFlags...,
					),
					Reason: "Complete the workflow after reviewing the dry run and getting operator approval",
				}})
			}
			return ch.Printer.PrettyPrintJSON(data)
		},
	}

	cmd.Flags().StringVar(&flags.workflow, "workflow", "", "Name of the workflow")
	cmd.Flags().StringVar(&flags.targetKeyspace, "target-keyspace", "", "Target keyspace")
	cmd.Flags().BoolVar(&flags.keepData, "keep-data", false, "Keep the source tables instead of dropping them. Use this when the source is an external keyspace")
	cmd.Flags().BoolVar(&flags.keepRoutingRules, "keep-routing-rules", false, "Keep the routing rules")
	cmd.Flags().BoolVar(&flags.renameTables, "rename-tables", false, "Rename source tables instead of dropping them")
	cmd.Flags().BoolVar(&flags.ignoreSourceKeyspace, "ignore-source-keyspace", false, "Complete without touching the source keyspace. Only use this when the source keyspace has been deleted or is unavailable")
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false, "Only show what would be done")
	cmd.MarkFlagRequired("workflow")           // nolint:errcheck
	cmd.MarkFlagRequired("target-keyspace")    // nolint:errcheck
	cmd.MarkFlagRequired("keep-data")          // nolint:errcheck
	cmd.MarkFlagRequired("keep-routing-rules") // nolint:errcheck

	return cmd
}

func waitForMoveTablesOperationResult(ctx context.Context, client *ps.Client, organization, database, branch, operationID string) (json.RawMessage, error) {
	request := &ps.GetVtctldOperationRequest{
		Organization: organization,
		Database:     database,
		Branch:       branch,
		ID:           operationID,
	}

	operation, err := client.Vtctld.GetOperation(ctx, request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, moveTablesOperationTimeoutError(organization, database, branch, operationID, nil, 0)
		}

		return nil, err
	}

	result, done, err := moveTablesOperationResult(operation, operationID)
	if done || err != nil {
		return result, err
	}

	timeout := moveTablesOperationTimeout(operation)
	pollCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(moveTablesOperationPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-pollCtx.Done():
			if errors.Is(pollCtx.Err(), context.DeadlineExceeded) {
				return nil, moveTablesOperationTimeoutError(organization, database, branch, operationID, operation, timeout)
			}

			return nil, pollCtx.Err()
		case <-ticker.C:
		}

		latest, err := client.Vtctld.GetOperation(pollCtx, request)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, moveTablesOperationTimeoutError(organization, database, branch, operationID, operation, timeout)
			}

			return nil, err
		}
		operation = latest

		result, done, err = moveTablesOperationResult(operation, operationID)
		if done || err != nil {
			return result, err
		}
	}
}

func moveTablesOperationTimeoutError(organization, database, branch, operationID string, operation *ps.VtctldOperation, timeout time.Duration) error {
	state := "still running"
	if operation != nil && operation.State != "" {
		state = fmt.Sprintf("still running (current state: %s)", operation.State)
	}
	checkCmd := fmt.Sprintf(
		"pscale api --org %s organizations/%s/databases/%s/branches/%s/vtctld/operations/%s",
		organization, organization, database, branch, operationID,
	)
	prefix := fmt.Sprintf("timed out waiting for vtctld operation %s", operationID)
	if timeout > 0 {
		prefix = fmt.Sprintf("timed out after %s waiting for vtctld operation %s", timeout, operationID)
	}
	return &cmdutil.Error{
		Msg:      fmt.Sprintf("%s; the operation is %s and has not failed. Check its status with: %s", prefix, state, checkCmd),
		ExitCode: cmdutil.ActionRequestedExitCode,
	}
}

func moveTablesOperationResult(operation *ps.VtctldOperation, operationID string) (json.RawMessage, bool, error) {
	if !operation.Completed {
		return nil, false, nil
	}

	switch operation.State {
	case "completed":
		if len(operation.Result) == 0 {
			return json.RawMessage(`{}`), true, nil
		}

		return operation.Result, true, nil
	case "failed", "cancelled":
		if operation.Error != "" {
			return nil, true, errors.New(operation.Error)
		}

		return nil, true, fmt.Errorf("vtctld operation %s ended in state %q", operationID, operation.State)
	default:
		return nil, true, fmt.Errorf("vtctld operation %s reached unexpected terminal state %q", operationID, operation.State)
	}
}

func moveTablesOperationTimeout(operation *ps.VtctldOperation) time.Duration {
	if operation.Timeout > 0 {
		timeout := time.Duration(operation.Timeout)*time.Second + moveTablesOperationTimeoutBuffer
		minTimeout := moveTablesOperationMinTimeout + moveTablesOperationTimeoutBuffer
		if timeout < minTimeout {
			return minTimeout
		}
		return timeout
	}

	return moveTablesOperationDefaultTimeout
}
