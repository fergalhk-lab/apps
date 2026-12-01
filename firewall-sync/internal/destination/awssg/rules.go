// Package awssg implements firewall.Destination for an AWS security group.
package awssg

import (
	"fmt"
	"net/netip"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

const ruleDescription = "firewall-sync"

func portText(p *int32) string {
	if p == nil {
		return "all"
	}
	return fmt.Sprint(*p)
}

// sourceText names the source of a rule: its CIDR, prefix list or referenced group.
func sourceText(r types.SecurityGroupRule) string {
	switch {
	case r.CidrIpv4 != nil:
		return *r.CidrIpv4
	case r.CidrIpv6 != nil:
		return *r.CidrIpv6
	case r.PrefixListId != nil:
		return *r.PrefixListId
	case r.ReferencedGroupInfo != nil && r.ReferencedGroupInfo.GroupId != nil:
		return *r.ReferencedGroupInfo.GroupId
	}
	return "unknown"
}

// toRule converts a security group rule. Only TCP, one port, one CIDR source
// rules are simple; everything else is foreign.
func toRule(r types.SecurityGroupRule) firewall.Rule {
	handle := aws.ToString(r.SecurityGroupRuleId)
	foreign := firewall.Rule{
		Foreign: true,
		Handle:  handle,
		Desc: fmt.Sprintf("%s/%s-%s from %s",
			aws.ToString(r.IpProtocol), portText(r.FromPort), portText(r.ToPort), sourceText(r)),
	}

	if aws.ToString(r.IpProtocol) != "tcp" || r.FromPort == nil || r.ToPort == nil || *r.FromPort != *r.ToPort {
		return foreign
	}
	cidr := aws.ToString(r.CidrIpv4)
	if cidr == "" {
		cidr = aws.ToString(r.CidrIpv6)
	}
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return foreign
	}
	simple := firewall.NewSimple(int(*r.FromPort), prefix)
	simple.Handle = handle
	return simple
}

func authorizeInput(groupID string, add []firewall.Rule) *ec2.AuthorizeSecurityGroupIngressInput {
	byPort := map[int]*types.IpPermission{}
	var ports []int
	for _, r := range add {
		perm := byPort[r.Port]
		if perm == nil {
			perm = &types.IpPermission{
				IpProtocol: aws.String("tcp"),
				FromPort:   aws.Int32(int32(r.Port)),
				ToPort:     aws.Int32(int32(r.Port)),
			}
			byPort[r.Port] = perm
			ports = append(ports, r.Port)
		}
		if r.Source.Addr().Is4() {
			perm.IpRanges = append(perm.IpRanges, types.IpRange{
				CidrIp:      aws.String(r.Source.String()),
				Description: aws.String(ruleDescription),
			})
		} else {
			perm.Ipv6Ranges = append(perm.Ipv6Ranges, types.Ipv6Range{
				CidrIpv6:    aws.String(r.Source.String()),
				Description: aws.String(ruleDescription),
			})
		}
	}
	slices.Sort(ports)

	perms := make([]types.IpPermission, 0, len(ports))
	for _, p := range ports {
		perms = append(perms, *byPort[p])
	}
	return &ec2.AuthorizeSecurityGroupIngressInput{
		GroupId:       aws.String(groupID),
		IpPermissions: perms,
	}
}

func revokeInput(groupID string, remove []firewall.Rule) *ec2.RevokeSecurityGroupIngressInput {
	ids := make([]string, 0, len(remove))
	for _, r := range remove {
		ids = append(ids, r.Handle.(string))
	}
	return &ec2.RevokeSecurityGroupIngressInput{
		GroupId:              aws.String(groupID),
		SecurityGroupRuleIds: ids,
	}
}
