package awssg

import (
	"net/netip"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

func tcpRule(id string, from, to int32) types.SecurityGroupRule {
	return types.SecurityGroupRule{
		SecurityGroupRuleId: aws.String(id),
		IpProtocol:          aws.String("tcp"),
		FromPort:            aws.Int32(from),
		ToPort:              aws.Int32(to),
	}
}

func TestToRule_SimpleIPv4(t *testing.T) {
	r := tcpRule("sgr-1", 443, 443)
	r.CidrIpv4 = aws.String("173.245.48.0/20")

	got := toRule(r)

	assert.False(t, got.Foreign)
	assert.Equal(t, 443, got.Port)
	assert.Equal(t, netip.MustParsePrefix("173.245.48.0/20"), got.Source)
	assert.Equal(t, "sgr-1", got.Handle)
}

func TestToRule_SimpleIPv6(t *testing.T) {
	r := tcpRule("sgr-2", 443, 443)
	r.CidrIpv6 = aws.String("2400:cb00::/32")

	got := toRule(r)

	assert.False(t, got.Foreign)
	assert.Equal(t, netip.MustParsePrefix("2400:cb00::/32"), got.Source)
}

func TestToRule_PortRange(t *testing.T) {
	r := tcpRule("sgr-3", 80, 85)
	r.CidrIpv4 = aws.String("0.0.0.0/0")

	got := toRule(r)

	assert.True(t, got.Foreign)
	assert.Equal(t, "tcp/80-85 from 0.0.0.0/0", got.Desc)
	assert.Equal(t, "sgr-3", got.Handle)
}

func TestToRule_AllTraffic(t *testing.T) {
	r := types.SecurityGroupRule{
		SecurityGroupRuleId: aws.String("sgr-4"),
		IpProtocol:          aws.String("-1"),
		CidrIpv4:            aws.String("0.0.0.0/0"),
	}

	var got firewall.Rule
	require.NotPanics(t, func() { got = toRule(r) })

	assert.True(t, got.Foreign)
	assert.Equal(t, "-1/all-all from 0.0.0.0/0", got.Desc)
}

func TestToRule_GroupSource(t *testing.T) {
	r := tcpRule("sgr-5", 443, 443)
	r.ReferencedGroupInfo = &types.ReferencedSecurityGroup{GroupId: aws.String("sg-9")}

	got := toRule(r)

	assert.True(t, got.Foreign)
	assert.Contains(t, got.Desc, "sg-9")
	assert.Equal(t, "sgr-5", got.Handle)
}

func TestToRule_PrefixListSource(t *testing.T) {
	r := tcpRule("sgr-6", 443, 443)
	r.PrefixListId = aws.String("pl-1")

	got := toRule(r)

	assert.True(t, got.Foreign)
	assert.Contains(t, got.Desc, "pl-1")
}

func TestAuthorizeInput(t *testing.T) {
	v4 := netip.MustParsePrefix("173.245.48.0/20")
	v6 := netip.MustParsePrefix("2400:cb00::/32")
	add := []firewall.Rule{
		firewall.NewSimple(443, v4),
		firewall.NewSimple(443, v6),
		firewall.NewSimple(22, v4),
	}

	got := authorizeInput("sg-1", add)

	assert.Equal(t, "sg-1", aws.ToString(got.GroupId))
	require.Len(t, got.IpPermissions, 2)

	p22, p443 := got.IpPermissions[0], got.IpPermissions[1]
	assert.Equal(t, int32(22), aws.ToInt32(p22.FromPort))
	assert.Equal(t, int32(22), aws.ToInt32(p22.ToPort))
	assert.Equal(t, int32(443), aws.ToInt32(p443.FromPort))
	assert.Equal(t, int32(443), aws.ToInt32(p443.ToPort))
	assert.Equal(t, "tcp", aws.ToString(p443.IpProtocol))

	require.Len(t, p443.IpRanges, 1)
	assert.Equal(t, "173.245.48.0/20", aws.ToString(p443.IpRanges[0].CidrIp))
	assert.Equal(t, ruleDescription, aws.ToString(p443.IpRanges[0].Description))
	require.Len(t, p443.Ipv6Ranges, 1)
	assert.Equal(t, "2400:cb00::/32", aws.ToString(p443.Ipv6Ranges[0].CidrIpv6))
	assert.Equal(t, ruleDescription, aws.ToString(p443.Ipv6Ranges[0].Description))
}

func TestRevokeInput(t *testing.T) {
	remove := []firewall.Rule{{Handle: "sgr-1"}, {Handle: "sgr-2"}}

	got := revokeInput("sg-1", remove)

	assert.Equal(t, "sg-1", aws.ToString(got.GroupId))
	assert.Equal(t, []string{"sgr-1", "sgr-2"}, got.SecurityGroupRuleIds)
}
