package notifier

import (
	"fmt"
	"log"
	"strings"

	"github.com/slack-go/slack"

	"github.com/riceChuang/resume-matcher/internal/config"
	"github.com/riceChuang/resume-matcher/internal/gmail"
	"github.com/riceChuang/resume-matcher/internal/matcher"
)

// SlackNotifier sends match results to a Slack channel.
type SlackNotifier struct {
	client    *slack.Client
	channelID string
	threshold int
}

// NewSlackNotifier creates a new Slack notifier.
func NewSlackNotifier(token, channelID string, threshold int) *SlackNotifier {
	return &SlackNotifier{
		client:    slack.New(token),
		channelID: channelID,
		threshold: threshold,
	}
}

// Notify sends match results to Slack if they meet the threshold.
// Each result is routed to the channel matching the job's category
// (via slackChannels map), falling back to the global default channel.
func (n *SlackNotifier) Notify(email *gmail.ParsedEmail, results []matcher.MatchResult, jobs []config.JobConfig, slackChannels map[string]string) {
	// Build job ID -> category lookup (use first category if available)
	jobCategory := make(map[string]string, len(jobs))
	for _, j := range jobs {
		if len(j.Categories) > 0 {
			jobCategory[j.ID] = j.Categories[0]
		}
	}

	for _, result := range results {
		if result.OverallScore < n.threshold {
			log.Printf("Skipping notification for %s - score %d below threshold %d",
				result.CandidateName, result.OverallScore, n.threshold)
			continue
		}

		// Determine target channel: job category -> channel, or global fallback
		channelID := n.channelID
		if cat, ok := jobCategory[result.JobID]; ok {
			if ch, ok := slackChannels[cat]; ok {
				channelID = ch
			}
		}

		blocks := n.buildBlocks(email, result)
		_, _, err := n.client.PostMessage(
			channelID,
			slack.MsgOptionBlocks(blocks...),
			slack.MsgOptionText(
				fmt.Sprintf("New resume match: %s for %s (Score: %d)",
					result.CandidateName, result.JobTitle, result.OverallScore),
				false,
			),
		)
		if err != nil {
			log.Printf("ERROR: sending slack message to %s: %v", channelID, err)
			continue
		}
		log.Printf("Sent Slack notification for %s → %s (score=%d, channel=%s)",
			result.CandidateName, result.JobTitle, result.OverallScore, channelID)
	}
}

func (n *SlackNotifier) buildBlocks(email *gmail.ParsedEmail, result matcher.MatchResult) []slack.Block {
	// Header
	headerText := fmt.Sprintf(":page_facing_up: %s — %s", result.CandidateName, result.JobTitle)
	header := slack.NewSectionBlock(
		slack.NewTextBlockObject(slack.MarkdownType, headerText, false, false),
		nil, nil,
	)

	divider := slack.NewDividerBlock()

	// Score and recommendation
	scoreEmoji := recommendationEmoji(result.Recommendation)
	fields := []*slack.TextBlockObject{
		slack.NewTextBlockObject(slack.MarkdownType,
			fmt.Sprintf("*Score:*\n%d / 100", result.OverallScore), false, false),
		slack.NewTextBlockObject(slack.MarkdownType,
			fmt.Sprintf("*Recommendation:*\n%s %s", scoreEmoji, result.Recommendation), false, false),
	}

	// Skills
	if len(result.SkillsMatch.Matched) > 0 {
		fields = append(fields,
			slack.NewTextBlockObject(slack.MarkdownType,
				fmt.Sprintf("*Matched Skills:*\n%s", strings.Join(result.SkillsMatch.Matched, ", ")), false, false),
		)
	}
	if len(result.SkillsMatch.Missing) > 0 {
		fields = append(fields,
			slack.NewTextBlockObject(slack.MarkdownType,
				fmt.Sprintf("*Missing Skills:*\n%s", strings.Join(result.SkillsMatch.Missing, ", ")), false, false),
		)
	}

	fieldsBlock := slack.NewSectionBlock(nil, fields, nil)

	// Experience
	expBlock := slack.NewSectionBlock(
		slack.NewTextBlockObject(slack.MarkdownType,
			fmt.Sprintf("*Experience:* %s", result.ExperienceMatch), false, false),
		nil, nil,
	)

	// Summary
	summaryBlock := slack.NewSectionBlock(
		slack.NewTextBlockObject(slack.MarkdownType,
			fmt.Sprintf("*AI Summary:*\n%s", result.Summary), false, false),
		nil, nil,
	)

	// Bonus skills (if any)
	var blocks []slack.Block
	blocks = append(blocks, header, divider, fieldsBlock, expBlock, summaryBlock)

	if len(result.SkillsMatch.Bonus) > 0 {
		bonusBlock := slack.NewSectionBlock(
			slack.NewTextBlockObject(slack.MarkdownType,
				fmt.Sprintf("*Bonus Skills:* %s", strings.Join(result.SkillsMatch.Bonus, ", ")), false, false),
			nil, nil,
		)
		blocks = append(blocks, bonusBlock)
	}

	// Gmail link
	blocks = append(blocks, slack.NewDividerBlock())
	linkBlock := slack.NewSectionBlock(
		slack.NewTextBlockObject(slack.MarkdownType,
			fmt.Sprintf(":email: <%s|View original email>", email.GmailMessageURL()), false, false),
		nil, nil,
	)
	blocks = append(blocks, linkBlock)

	return blocks
}

func recommendationEmoji(rec string) string {
	switch rec {
	case "STRONG_MATCH":
		return ":star:"
	case "GOOD_MATCH":
		return ":thumbsup:"
	case "PARTIAL_MATCH":
		return ":thinking_face:"
	case "WEAK_MATCH":
		return ":x:"
	default:
		return ":grey_question:"
	}
}
