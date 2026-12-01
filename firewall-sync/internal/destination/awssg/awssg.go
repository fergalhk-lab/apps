package awssg

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

// Destination is one AWS security group, looked up by name.
type Destination struct {
	client  *ec2.Client
	name    string
	vpcID   string
	groupID string // resolved on first use
}

var _ firewall.Destination = (*Destination)(nil)

// New loads the default AWS configuration and returns a Destination for the
// named security group. vpcID may be empty.
func New(ctx context.Context, name, vpcID string) (*Destination, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return &Destination{client: ec2.NewFromConfig(cfg), name: name, vpcID: vpcID}, nil
}

func (d *Destination) resolveGroupID(ctx context.Context) (string, error) {
	if d.groupID != "" {
		return d.groupID, nil
	}
	filters := []types.Filter{{Name: aws.String("group-name"), Values: []string{d.name}}}
	if d.vpcID != "" {
		filters = append(filters, types.Filter{Name: aws.String("vpc-id"), Values: []string{d.vpcID}})
	}
	pager := ec2.NewDescribeSecurityGroupsPaginator(d.client, &ec2.DescribeSecurityGroupsInput{Filters: filters})
	var matches []types.SecurityGroup
	for pager.HasMorePages() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return "", fmt.Errorf("describe security group %q: %w", d.name, err)
		}
		matches = append(matches, page.SecurityGroups...)
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("security group %q not found", d.name)
	case 1:
		d.groupID = aws.ToString(matches[0].GroupId)
		return d.groupID, nil
	}
	return "", fmt.Errorf("security group name %q matches %d groups, set --vpc-id", d.name, len(matches))
}

func (d *Destination) InboundRules(ctx context.Context) ([]firewall.Rule, error) {
	groupID, err := d.resolveGroupID(ctx)
	if err != nil {
		return nil, err
	}
	pager := ec2.NewDescribeSecurityGroupRulesPaginator(d.client, &ec2.DescribeSecurityGroupRulesInput{
		Filters: []types.Filter{{Name: aws.String("group-id"), Values: []string{groupID}}},
	})
	var rules []firewall.Rule
	for pager.HasMorePages() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describe rules of security group %q: %w", d.name, err)
		}
		for _, r := range page.SecurityGroupRules {
			if aws.ToBool(r.IsEgress) {
				continue
			}
			rules = append(rules, toRule(r))
		}
	}
	return rules, nil
}

func (d *Destination) Apply(ctx context.Context, plan firewall.Plan) error {
	groupID, err := d.resolveGroupID(ctx)
	if err != nil {
		return err
	}
	if len(plan.Add) > 0 {
		if _, err := d.client.AuthorizeSecurityGroupIngress(ctx, authorizeInput(groupID, plan.Add)); err != nil {
			return fmt.Errorf("authorize ingress on security group %q: %w", d.name, err)
		}
	}
	if len(plan.Remove) > 0 {
		if _, err := d.client.RevokeSecurityGroupIngress(ctx, revokeInput(groupID, plan.Remove)); err != nil {
			return fmt.Errorf("revoke ingress on security group %q: %w", d.name, err)
		}
	}
	return nil
}
