package provider

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/CiscoDevNet/terraform-provider-fmc/internal/provider/helpers"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/netascode/go-fmc"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

var (
	_ resource.Resource                = &DeviceDHCPRelaySettingsResource{}
	_ resource.ResourceWithImportState = &DeviceDHCPRelaySettingsResource{}
)

func NewDeviceDHCPRelaySettingsResource() resource.Resource {
	return &DeviceDHCPRelaySettingsResource{}
}

type DeviceDHCPRelaySettingsResource struct {
	client *fmc.Client
}

func (r *DeviceDHCPRelaySettingsResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_device_dhcp_relay_settings"
}

func (r *DeviceDHCPRelaySettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*FmcProviderData).Client
}

func (r *DeviceDHCPRelaySettingsResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "This resource manages DHCP relay settings for a device.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Id of the DHCP relay settings object.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "Name of the FMC domain.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"device_id": schema.StringAttribute{
				MarkdownDescription: "Id of the parent device.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Type of the object, this value is always 'DHCPRelaySettings'.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"ipv4_timeout_in_sec": schema.Int64Attribute{
				MarkdownDescription: "IPv4 relay timeout in seconds.",
				Optional:            true,
				Computed:            true,
			},
			"ipv6_timeout_in_sec": schema.Int64Attribute{
				MarkdownDescription: "IPv6 relay timeout in seconds.",
				Optional:            true,
				Computed:            true,
			},
			"trust_all_information": schema.BoolAttribute{
				MarkdownDescription: "Whether to trust all relay information.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"dhcp_relay_agent": schema.ListNestedAttribute{
				MarkdownDescription: "Relay-enabled client-side interfaces.",
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"enable_dhcp_ipv4_relay": schema.BoolAttribute{
							Required: true,
						},
						"enable_dhcp_ipv6_relay": schema.BoolAttribute{
							Required: true,
						},
						"set_route": schema.BoolAttribute{
							Required: true,
						},
						"interface_id": schema.StringAttribute{
							Required: true,
						},
						"interface_name": schema.StringAttribute{
							Required: true,
						},
						"interface_type": schema.StringAttribute{
							Required: true,
						},
					},
				},
			},
			"dhcp_relay_servers": schema.ListNestedAttribute{
				MarkdownDescription: "DHCP servers and the client-side interfaces using them.",
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"server_id": schema.StringAttribute{
							Required: true,
						},
						"interface_id": schema.StringAttribute{
							Optional: true,
						},
						"interface_name": schema.StringAttribute{
							Optional: true,
						},
						"interface_type": schema.StringAttribute{
							Optional: true,
						},
						"clientside_interfaces": schema.ListNestedAttribute{
							Optional: true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"id": schema.StringAttribute{
										Required: true,
									},
									"name": schema.StringAttribute{
										Required: true,
									},
									"type": schema.StringAttribute{
										Required: true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

type DeviceDHCPRelaySettings struct {
	Id                  types.String `tfsdk:"id"`
	Domain              types.String `tfsdk:"domain"`
	DeviceId            types.String `tfsdk:"device_id"`
	Type                types.String `tfsdk:"type"`
	TrustAllInformation types.Bool   `tfsdk:"trust_all_information"`
	IPv4TimeoutInSec    types.Int64  `tfsdk:"ipv4_timeout_in_sec"`
	IPv6TimeoutInSec    types.Int64  `tfsdk:"ipv6_timeout_in_sec"`
	DHCPRelayAgent      types.List   `tfsdk:"dhcp_relay_agent"`
	DHCPRelayServers    types.List   `tfsdk:"dhcp_relay_servers"`
}

func dhcpRelayAgentObjectType() types.ObjectType {
	return types.ObjectType{
		AttrTypes: map[string]attr.Type{
			"enable_dhcp_ipv4_relay": types.BoolType,
			"enable_dhcp_ipv6_relay": types.BoolType,
			"set_route":              types.BoolType,
			"interface_id":           types.StringType,
			"interface_name":         types.StringType,
			"interface_type":         types.StringType,
		},
	}
}

func dhcpRelayServerClientsideObjectType() types.ObjectType {
	return types.ObjectType{
		AttrTypes: map[string]attr.Type{
			"id":   types.StringType,
			"name": types.StringType,
			"type": types.StringType,
		},
	}
}

func dhcpRelayServerObjectType() types.ObjectType {
	return types.ObjectType{
		AttrTypes: map[string]attr.Type{
			"server_id":      types.StringType,
			"interface_id":   types.StringType,
			"interface_name": types.StringType,
			"interface_type": types.StringType,
			"clientside_interfaces": types.ListType{
				ElemType: dhcpRelayServerClientsideObjectType(),
			},
		},
	}
}

func stringAttr(attrs map[string]attr.Value, key string) string {
	v, ok := attrs[key]
	if !ok {
		return ""
	}
	s, ok := v.(types.String)
	if !ok || s.IsNull() || s.IsUnknown() {
		return ""
	}
	return s.ValueString()
}

func boolAttr(attrs map[string]attr.Value, key string) (bool, bool) {
	v, ok := attrs[key]
	if !ok {
		return false, false
	}
	b, ok := v.(types.Bool)
	if !ok || b.IsNull() || b.IsUnknown() {
		return false, false
	}
	return b.ValueBool(), true
}

func listAttr(attrs map[string]attr.Value, key string) (types.List, bool) {
	v, ok := attrs[key]
	if !ok {
		return types.List{}, false
	}
	l, ok := v.(types.List)
	if !ok || l.IsNull() || l.IsUnknown() {
		return types.List{}, false
	}
	return l, true
}

func listToObjects(ctx context.Context, list types.List) ([]types.Object, error) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	var objs []types.Object
	diags := list.ElementsAs(ctx, &objs, false)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to decode list elements")
	}

	return objs, nil
}

func (d DeviceDHCPRelaySettings) toBody(ctx context.Context) (string, error) {
	body := "{}"

	if !d.Id.IsNull() && !d.Id.IsUnknown() && d.Id.ValueString() != "" {
		body, _ = sjson.Set(body, "id", d.Id.ValueString())
	}

	body, _ = sjson.Set(body, "type", "DHCPRelaySettings")
	body, _ = sjson.Set(body, "trustAllInformation", d.TrustAllInformation.ValueBool())

	if !d.IPv4TimeoutInSec.IsNull() && !d.IPv4TimeoutInSec.IsUnknown() {
		body, _ = sjson.Set(body, "ipv4TimeoutInSec", strconv.FormatInt(d.IPv4TimeoutInSec.ValueInt64(), 10))
	}
	if !d.IPv6TimeoutInSec.IsNull() && !d.IPv6TimeoutInSec.IsUnknown() {
		body, _ = sjson.Set(body, "ipv6TimeoutInSec", strconv.FormatInt(d.IPv6TimeoutInSec.ValueInt64(), 10))
	}

	body, _ = sjson.Set(body, "dhcpRelayAgent", []any{})
	body, _ = sjson.Set(body, "dhcpRelayServers", []any{})

	agentObjs, err := listToObjects(ctx, d.DHCPRelayAgent)
	if err != nil {
		return "", fmt.Errorf("failed to decode dhcp_relay_agent: %w", err)
	}

	for _, obj := range agentObjs {
		attrs := obj.Attributes()
		item := ""

		if v, ok := boolAttr(attrs, "set_route"); ok {
			item, _ = sjson.Set(item, "setRoute", v)
		}
		if v, ok := boolAttr(attrs, "enable_dhcp_ipv4_relay"); ok {
			item, _ = sjson.Set(item, "enableDHCPIPv4Relay", v)
		}
		if v, ok := boolAttr(attrs, "enable_dhcp_ipv6_relay"); ok {
			item, _ = sjson.Set(item, "enableDHCPIPv6Relay", v)
		}

		interfaceID := stringAttr(attrs, "interface_id")
		if interfaceID == "" {
			return "", fmt.Errorf("dhcp_relay_agent.interface_id is required")
		}
		item, _ = sjson.Set(item, "interface.id", interfaceID)
		
		interfaceName := stringAttr(attrs, "interface_name")
		if interfaceName == "" {
			return "", fmt.Errorf("dhcp_relay_agent.interface_name is required by FMC")
		}
		item, _ = sjson.Set(item, "interface.name", interfaceName)
		
		interfaceType := stringAttr(attrs, "interface_type")
		if interfaceType == "" {
			interfaceType = "SubInterface"
		}
		item, _ = sjson.Set(item, "interface.type", interfaceType)

		body, _ = sjson.SetRaw(body, "dhcpRelayAgent.-1", item)
	}

	serverObjs, err := listToObjects(ctx, d.DHCPRelayServers)
	if err != nil {
		return "", fmt.Errorf("failed to decode dhcp_relay_servers: %w", err)
	}

	for _, obj := range serverObjs {
		attrs := obj.Attributes()
		item := ""

		serverID := stringAttr(attrs, "server_id")
		if serverID == "" {
			return "", fmt.Errorf("dhcp_relay_servers.server_id is required")
		}
		item, _ = sjson.Set(item, "server.id", serverID)

		if clientsideList, ok := listAttr(attrs, "clientside_interfaces"); ok {
			clientsideObjs, err := listToObjects(ctx, clientsideList)
			if err != nil {
				return "", fmt.Errorf("failed to decode dhcp_relay_servers.clientside_interfaces: %w", err)
			}

			if len(clientsideObjs) > 0 {
				item, _ = sjson.Set(item, "clientsideInterfaces", []any{})
			}

			for _, csObj := range clientsideObjs {
				csAttrs := csObj.Attributes()
				csItem := ""

				id := stringAttr(csAttrs, "id")
				if id == "" {
					return "", fmt.Errorf("dhcp_relay_servers.clientside_interfaces.id is required")
				}
				csItem, _ = sjson.Set(csItem, "id", id)

				name := stringAttr(csAttrs, "name")
				if name == "" {
					return "", fmt.Errorf("dhcp_relay_servers.clientside_interfaces.name is required")
				}
				csItem, _ = sjson.Set(csItem, "name", name)

				csType := stringAttr(csAttrs, "type")
				if csType == "" {
					csType = "SubInterface"
				}
				csItem, _ = sjson.Set(csItem, "type", csType)

				item, _ = sjson.SetRaw(item, "clientsideInterfaces.-1", csItem)
			}
		}

		// Only include outer interface if explicitly configured.
		if interfaceID := stringAttr(attrs, "interface_id"); interfaceID != "" {
			item, _ = sjson.Set(item, "interface.id", interfaceID)

			interfaceType := stringAttr(attrs, "interface_type")
			if interfaceType == "" {
				interfaceType = "SubInterface"
			}
			item, _ = sjson.Set(item, "interface.type", interfaceType)
		}

		body, _ = sjson.SetRaw(body, "dhcpRelayServers.-1", item)
	}

	return body, nil
}

func (d *DeviceDHCPRelaySettings) fromBody(res gjson.Result) {
	if val := res.Get("id"); val.Exists() {
		d.Id = types.StringValue(val.String())
	}
	if val := res.Get("type"); val.Exists() {
		d.Type = types.StringValue(val.String())
	} else {
		d.Type = types.StringValue("DHCPRelaySettings")
	}
	if val := res.Get("trustAllInformation"); val.Exists() {
		d.TrustAllInformation = types.BoolValue(val.Bool())
	}

	if val := res.Get("ipv4TimeoutInSec"); val.Exists() && val.String() != "" {
		v, _ := strconv.ParseInt(val.String(), 10, 64)
		d.IPv4TimeoutInSec = types.Int64Value(v)
	} else {
		d.IPv4TimeoutInSec = types.Int64Null()
	}

	if val := res.Get("ipv6TimeoutInSec"); val.Exists() && val.String() != "" {
		v, _ := strconv.ParseInt(val.String(), 10, 64)
		d.IPv6TimeoutInSec = types.Int64Value(v)
	} else {
		d.IPv6TimeoutInSec = types.Int64Null()
	}

	agentVals := make([]attr.Value, 0)
	for _, item := range res.Get("dhcpRelayAgent").Array() {
		attrs := map[string]attr.Value{
			"enable_dhcp_ipv4_relay": types.BoolValue(item.Get("enableDHCPIPv4Relay").Bool()),
			"enable_dhcp_ipv6_relay": types.BoolValue(item.Get("enableDHCPIPv6Relay").Bool()),
			"set_route":              types.BoolValue(item.Get("setRoute").Bool()),
			"interface_id":           types.StringNull(),
			"interface_name":         types.StringNull(),
			"interface_type":         types.StringNull(),
		}

		if v := item.Get("interface.id"); v.Exists() && v.String() != "" {
			attrs["interface_id"] = types.StringValue(v.String())
		}
		if v := item.Get("interface.name"); v.Exists() && v.String() != "" {
			attrs["interface_name"] = types.StringValue(v.String())
		}
		if v := item.Get("interface.type"); v.Exists() && v.String() != "" {
			attrs["interface_type"] = types.StringValue(v.String())
		}

		agentVals = append(agentVals, types.ObjectValueMust(
			dhcpRelayAgentObjectType().AttrTypes,
			attrs,
		))
	}
	d.DHCPRelayAgent = types.ListValueMust(dhcpRelayAgentObjectType(), agentVals)

	serverVals := make([]attr.Value, 0)
	for _, item := range res.Get("dhcpRelayServers").Array() {
		clientsideVals := make([]attr.Value, 0)
		for _, cs := range item.Get("clientsideInterfaces").Array() {
			csAttrs := map[string]attr.Value{
				"id":   types.StringNull(),
				"name": types.StringNull(),
				"type": types.StringNull(),
			}

			if v := cs.Get("id"); v.Exists() && v.String() != "" {
				csAttrs["id"] = types.StringValue(v.String())
			}
			if v := cs.Get("name"); v.Exists() && v.String() != "" {
				csAttrs["name"] = types.StringValue(v.String())
			}
			if v := cs.Get("type"); v.Exists() && v.String() != "" {
				csAttrs["type"] = types.StringValue(v.String())
			}

			clientsideVals = append(clientsideVals, types.ObjectValueMust(
				dhcpRelayServerClientsideObjectType().AttrTypes,
				csAttrs,
			))
		}

		serverAttrs := map[string]attr.Value{
			"server_id":      types.StringNull(),
			"interface_id":   types.StringNull(),
			"interface_name": types.StringNull(),
			"interface_type": types.StringNull(),
			"clientside_interfaces": types.ListValueMust(
				dhcpRelayServerClientsideObjectType(),
				clientsideVals,
			),
		}

		if v := item.Get("server.id"); v.Exists() && v.String() != "" {
			serverAttrs["server_id"] = types.StringValue(v.String())
		}
		if v := item.Get("interface.id"); v.Exists() && v.String() != "" {
			serverAttrs["interface_id"] = types.StringValue(v.String())
		}
		if v := item.Get("interface.name"); v.Exists() && v.String() != "" {
			serverAttrs["interface_name"] = types.StringValue(v.String())
		}
		if v := item.Get("interface.type"); v.Exists() && v.String() != "" {
			serverAttrs["interface_type"] = types.StringValue(v.String())
		}

		serverVals = append(serverVals, types.ObjectValueMust(
			dhcpRelayServerObjectType().AttrTypes,
			serverAttrs,
		))
	}
	d.DHCPRelayServers = types.ListValueMust(dhcpRelayServerObjectType(), serverVals)
}

func (d DeviceDHCPRelaySettings) toBodyDelete() string {
	body := "{}"
	if !d.Id.IsNull() && !d.Id.IsUnknown() && d.Id.ValueString() != "" {
		body, _ = sjson.Set(body, "id", d.Id.ValueString())
	}
	body, _ = sjson.Set(body, "type", "DHCPRelaySettings")
	body, _ = sjson.Set(body, "trustAllInformation", d.TrustAllInformation.ValueBool())
	body, _ = sjson.Set(body, "dhcpRelayAgent", []any{})
	body, _ = sjson.Set(body, "dhcpRelayServers", []any{})
	return body
}

func (d DeviceDHCPRelaySettings) getPath() string {
	return fmt.Sprintf(
		"/api/fmc_config/v1/domain/{DOMAIN_UUID}/devices/devicerecords/%s/dhcp/dhcprelaysettings",
		url.QueryEscape(d.DeviceId.ValueString()),
	)
}

func (r *DeviceDHCPRelaySettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan DeviceDHCPRelaySettings
	diags := req.Plan.Get(ctx, &plan)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	reqMods := [](func(*fmc.Req)){}
	if !plan.Domain.IsNull() && plan.Domain.ValueString() != "" {
		reqMods = append(reqMods, fmc.DomainName(plan.Domain.ValueString()))
	}

	res, err := r.client.Get(plan.getPath(), reqMods...)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to retrieve DHCP relay settings (GET), got error: %s", err))
		return
	}

	items := res.Get("items").Array()
	if len(items) != 1 {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Expected 1 DHCP relay settings object, got %d. Make sure the device supports DHCP relay.", len(items)))
		return
	}

	plan.Id = types.StringValue(items[0].Get("id").String())

	body, err := plan.toBody(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to build DHCP relay settings request body, got error: %s", err))
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("DHCP relay PUT body: %s", body))

	urlPath := plan.getPath() + "/" + url.QueryEscape(plan.Id.ValueString())
	_, err = r.client.Put(urlPath, body, reqMods...)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to configure DHCP relay settings (PUT), got error: %s", err))
		return
	}

	res, err = r.client.Get(urlPath, reqMods...)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to verify DHCP relay settings after update (GET), got error: %s", err))
		return
	}

	newState := plan
	newState.fromBody(res)

	diags = resp.State.Set(ctx, &newState)
	resp.Diagnostics.Append(diags...)
}

func (r *DeviceDHCPRelaySettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state DeviceDHCPRelaySettings
	diags := req.State.Get(ctx, &state)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	reqMods := [](func(*fmc.Req)){}
	if !state.Domain.IsNull() && state.Domain.ValueString() != "" {
		reqMods = append(reqMods, fmc.DomainName(state.Domain.ValueString()))
	}

	urlPath := state.getPath() + "/" + url.QueryEscape(state.Id.ValueString())
	res, err := r.client.Get(urlPath, reqMods...)
	if err != nil && strings.Contains(err.Error(), "StatusCode 404") {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to retrieve DHCP relay settings (GET), got error: %s", err))
		return
	}

	state.fromBody(res)

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *DeviceDHCPRelaySettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state DeviceDHCPRelaySettings
	diags := req.Plan.Get(ctx, &plan)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}
	diags = req.State.Get(ctx, &state)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	reqMods := [](func(*fmc.Req)){}
	if !plan.Domain.IsNull() && plan.Domain.ValueString() != "" {
		reqMods = append(reqMods, fmc.DomainName(plan.Domain.ValueString()))
	}

	plan.Id = state.Id

	body, err := plan.toBody(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to build DHCP relay settings request body, got error: %s", err))
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("DHCP relay PUT body: %s", body))

	urlPath := state.getPath() + "/" + url.QueryEscape(state.Id.ValueString())
	_, err = r.client.Put(urlPath, body, reqMods...)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to update DHCP relay settings (PUT), got error: %s", err))
		return
	}

	res, err := r.client.Get(urlPath, reqMods...)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to verify DHCP relay settings after update (GET), got error: %s", err))
		return
	}

	newState := plan
	newState.fromBody(res)

	diags = resp.State.Set(ctx, &newState)
	resp.Diagnostics.Append(diags...)
}

func (r *DeviceDHCPRelaySettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state DeviceDHCPRelaySettings
	diags := req.State.Get(ctx, &state)
	if resp.Diagnostics.Append(diags...); resp.Diagnostics.HasError() {
		return
	}

	reqMods := [](func(*fmc.Req)){}
	if !state.Domain.IsNull() && state.Domain.ValueString() != "" {
		reqMods = append(reqMods, fmc.DomainName(state.Domain.ValueString()))
	}

	urlPath := state.getPath() + "/" + url.QueryEscape(state.Id.ValueString())
	body := state.toBodyDelete()

	tflog.Debug(ctx, fmt.Sprintf("DHCP relay delete PUT body: %s", body))

	_, err := r.client.Put(urlPath, body, reqMods...)
	if err != nil && !strings.Contains(err.Error(), "StatusCode 404") {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Failed to clear DHCP relay settings (PUT), got error: %s", err))
		return
	}

	resp.State.RemoveResource(ctx)
}

func (r *DeviceDHCPRelaySettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var inputPattern = regexp.MustCompile(`^(?:(?P<domain>[^\s,]+),)?(?P<device_id>[^\s,]+),(?P<id>[^\s,]+?)$`)
	match := inputPattern.FindStringSubmatch(req.ID)
	if match == nil {
		errMsg := "Failed to parse import parameters.\nPlease provide import string in the following format: <domain>,<device_id>,<id>\n<domain> is optional.\n" + fmt.Sprintf("Got: %q", req.ID)
		resp.Diagnostics.AddError("Import error", errMsg)
		return
	}

	if idx := inputPattern.SubexpIndex("domain"); idx != -1 && match[idx] != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), match[idx])...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), match[inputPattern.SubexpIndex("id")])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("device_id"), match[inputPattern.SubexpIndex("device_id")])...)

	helpers.SetFlagImporting(ctx, true, resp.Private, &resp.Diagnostics)
}
