package ipamfederation

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	universalddiclient "github.com/infobloxopen/universal-ddi-go-client/client"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &ForwardLookingDelegationResource{}
var _ resource.ResourceWithImportState = &ForwardLookingDelegationResource{}
var _ resource.ResourceWithValidateConfig = &ForwardLookingDelegationResource{}

func NewForwardLookingDelegationResource() resource.Resource {
	return &ForwardLookingDelegationResource{}
}

// ForwardLookingDelegationResource defines the resource implementation.
type ForwardLookingDelegationResource struct {
	client *universalddiclient.APIClient
}

func (r *ForwardLookingDelegationResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + "federation_forward_looking_delegation"
}

func (r *ForwardLookingDelegationResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Forward Looking Delegation.\n\nA __ForwardLookingDelegation__ object (_federation/forward_looking_delegation_) is a set of contiguous IP addresses with no gap, expressed as a CIDR block. It may be used to allocate unique space for future resources which will ultimately hold a Delegation for the same CIDR block.",
		Attributes:          ForwardLookingDelegationResourceSchemaAttributes,
	}
}

func (r *ForwardLookingDelegationResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*universalddiclient.APIClient)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *universalddiclient.APIClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

func (r *ForwardLookingDelegationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ForwardLookingDelegationModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	apiRes, _, err := r.client.IPAMFederationAPI.
		ForwardLookingDelegationAPI.
		Create(ctx).
		Body(*data.Expand(ctx, &resp.Diagnostics, true)).
		Execute()
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create ForwardLookingDelegation, got error: %s", err))
		return
	}

	res := apiRes.GetResult()
	data.Flatten(ctx, &res, &resp.Diagnostics)

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ForwardLookingDelegationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ForwardLookingDelegationModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	apiRes, httpRes, err := r.client.IPAMFederationAPI.
		ForwardLookingDelegationAPI.
		Read(ctx, data.Id.ValueString()).
		Execute()
	if err != nil {
		if httpRes != nil && httpRes.StatusCode == http.StatusNotFound {
			// The platform automatically converts a Forward Looking Delegation into a
			// Delegation once the network is provisioned, after which the FLD id returns 404.
			// If a Delegation exists for the same address/cidr, keep the last known state
			// instead of removing it, so that Terraform does not try to re-create the FLD.
			converted, convErr := r.convertedToDelegation(ctx, data.Address.ValueString(), data.Cidr.ValueInt64())
			if convErr != nil {
				resp.Diagnostics.AddError("Client Error", fmt.Sprintf("ForwardLookingDelegation %s was not found and checking for a converted Delegation failed, got error: %s", data.Id.ValueString(), convErr))
				return
			}
			if converted {
				resp.Diagnostics.AddWarning(
					"ForwardLookingDelegation converted to Delegation",
					fmt.Sprintf("ForwardLookingDelegation %s (%s/%d) has been converted to a Delegation by the platform. "+
						"The last known state is retained. You may want to stop managing this resource in Terraform",
						data.Id.ValueString(), data.Address.ValueString(), data.Cidr.ValueInt64()),
				)
				return
			}
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read ForwardLookingDelegation, got error: %s", err))
		return
	}

	res := apiRes.GetResult()
	data.Flatten(ctx, &res, &resp.Diagnostics)

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// convertedToDelegation reports whether a Delegation exists for the given address and cidr,
// which indicates that a Forward Looking Delegation was converted by the platform.
func (r *ForwardLookingDelegationResource) convertedToDelegation(ctx context.Context, address string, cidr int64) (bool, error) {
	if address == "" {
		return false, nil
	}
	filter := fmt.Sprintf("address=='%s' and cidr==%d", address, cidr)
	apiRes, _, err := r.client.IPAMFederationAPI.
		DelegationAPI.
		List(ctx).
		Filter(filter).
		Limit(1).
		Execute()
	if err != nil {
		return false, err
	}
	return len(apiRes.GetResults()) > 0, nil
}

func (r *ForwardLookingDelegationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ForwardLookingDelegationModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	apiRes, httpRes, err := r.client.IPAMFederationAPI.
		ForwardLookingDelegationAPI.
		Update(ctx, data.Id.ValueString()).
		Body(*data.Expand(ctx, &resp.Diagnostics, false)).
		Execute()
	if err != nil {
		if httpRes != nil && httpRes.StatusCode == http.StatusNotFound {
			if converted, convErr := r.convertedToDelegation(ctx, data.Address.ValueString(), data.Cidr.ValueInt64()); convErr == nil && converted {
				resp.Diagnostics.AddError(
					"ForwardLookingDelegation converted to Delegation",
					fmt.Sprintf("ForwardLookingDelegation %s has been converted to a Delegation and can no longer be updated. "+
						"You may want to stop managing this resource in Terraform.", data.Id.ValueString()),
				)
				return
			}
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update ForwardLookingDelegation, got error: %s", err))
		return
	}

	res := apiRes.GetResult()
	data.Flatten(ctx, &res, &resp.Diagnostics)

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ForwardLookingDelegationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ForwardLookingDelegationModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	httpRes, err := r.client.IPAMFederationAPI.
		ForwardLookingDelegationAPI.
		Delete(ctx, data.Id.ValueString()).
		Execute()
	if err != nil {
		if httpRes != nil && httpRes.StatusCode == http.StatusNotFound {
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete ForwardLookingDelegation, got error: %s", err))
		return
	}
}

func (r *ForwardLookingDelegationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *ForwardLookingDelegationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data ForwardLookingDelegationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.Address.IsNull() || data.Address.IsUnknown() || data.Cidr.IsNull() || data.Cidr.IsUnknown() {
		return
	}

	ip, diags := data.Address.ValueIPAddress()
	if diags.HasError() {
		return
	}

	if ip.Is4() && data.Cidr.ValueInt64() > 32 {
		resp.Diagnostics.AddAttributeError(
			path.Root("cidr"),
			"Invalid CIDR",
			fmt.Sprintf("\"cidr\" must be between 1 and 32 for the IPv4 address %q, got %d.", data.Address.ValueString(), data.Cidr.ValueInt64()),
		)
	}
}
