package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/google/go-github/v43/github"
)

func retrieveApprovers(client *github.Client, repoOwner string) ([]string, error) {
	workflowInitiator := os.Getenv(envVarWorkflowInitiator)
	shouldExcludeWorkflowInitiatorRaw := os.Getenv(envVarExcludeWorkflowInitiatorAsApprover)
	shouldExcludeWorkflowInitiator, parseBoolErr := strconv.ParseBool(shouldExcludeWorkflowInitiatorRaw)
	if parseBoolErr != nil {
		return nil, fmt.Errorf("error parsing exclude-workflow-initiator-as-approver flag: %w", parseBoolErr)
	}

	approvers := []string{}
	requiredApproversRaw := os.Getenv(envVarApprovers)
	requiredApprovers := strings.Split(requiredApproversRaw, ",")

	for _, approverUser := range requiredApprovers {
		// Skip empty entries left by a trailing or doubled comma; an empty
		// login cannot be assigned and would inflate the approver count.
		approverUser = strings.TrimSpace(approverUser)
		if approverUser == "" {
			continue
		}
		expandedUsers := expandGroupFromUser(client, repoOwner, approverUser, workflowInitiator, shouldExcludeWorkflowInitiator)
		if expandedUsers != nil {
			approvers = append(approvers, expandedUsers...)
		} else if strings.EqualFold(workflowInitiator, approverUser) && shouldExcludeWorkflowInitiator {
			fmt.Printf("Not adding user '%s' as an approver as they are the workflow initiator\n", approverUser)
		} else {
			approvers = append(approvers, approverUser)
		}
	}

	approvers = deduplicateUsers(approvers)

	// Without approvers nobody can ever approve or deny, and the action would
	// wait until the job times out. Fail now with a message that says why.
	if len(approvers) == 0 {
		if shouldExcludeWorkflowInitiator {
			return nil, fmt.Errorf("error: no approvers left after excluding the workflow initiator '%s'; add another approver or disable exclude-workflow-initiator-as-approver", workflowInitiator)
		}
		return nil, fmt.Errorf("error: no approvers found in '%s'", requiredApproversRaw)
	}

	minimumApprovalsRaw := os.Getenv(envVarMinimumApprovals)
	minimumApprovals := len(approvers)
	var err error
	if minimumApprovalsRaw != "" {
		minimumApprovals, err = strconv.Atoi(minimumApprovalsRaw)
		if err != nil {
			return nil, fmt.Errorf("error parsing minimum number of approvals: %w", err)
		}
	}

	// 0 keeps its existing meaning of "all approvers". A negative value can
	// never be reached, so the action would wait forever.
	if minimumApprovals < 0 {
		return nil, fmt.Errorf("error: minimum required approvals (%d) cannot be negative", minimumApprovals)
	}

	if minimumApprovals > len(approvers) {
		return nil, fmt.Errorf("error: minimum required approvals (%d) is greater than the total number of approvers (%d)", minimumApprovals, len(approvers))
	}

	return approvers, nil
}

func expandGroupFromUser(client *github.Client, org, userOrTeam string, workflowInitiator string, shouldExcludeWorkflowInitiator bool) []string {
	fmt.Printf("Attempting to expand user %s/%s as a group (may not succeed)\n", org, userOrTeam)

	// GitHub replaces periods in the team name with hyphens. If a period is
	// passed to the request it would result in a 404. So we need to replace
	// and occurrences with a hyphen.
	formattedUserOrTeam := strings.ReplaceAll(userOrTeam, ".", "-")

	users, _, err := client.Teams.ListTeamMembersBySlug(context.Background(), org, formattedUserOrTeam, &github.TeamListTeamMembersOptions{})
	if err != nil {
		fmt.Printf("%v\n", err)
		return nil
	}

	userNames := make([]string, 0, len(users))
	for _, user := range users {
		userName := user.GetLogin()
		if strings.EqualFold(userName, workflowInitiator) && shouldExcludeWorkflowInitiator {
			fmt.Printf("Not adding user '%s' from group '%s' as an approver as they are the workflow initiator\n", userName, userOrTeam)
		} else {
			userNames = append(userNames, userName)
		}
	}

	return userNames
}

// deduplicateUsers removes repeated logins, keeping the first spelling seen.
// GitHub logins are case-insensitive and comment authors are matched with
// strings.EqualFold, so "alice" and "Alice" must count as one approver.
// Otherwise a single person could satisfy more than one required approval.
func deduplicateUsers(users []string) []string {
	seen := make(map[string]struct{}, len(users))
	uniqUsers := []string{}
	for _, user := range users {
		key := strings.ToLower(user)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		uniqUsers = append(uniqUsers, user)
	}
	return uniqUsers
}
