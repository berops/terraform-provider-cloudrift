package provider

import (
	"context"
	"fmt"

	"github.com/berops/terraform-provider-cloudrift/pkg/cloudriftapi"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &instanceTypesSource{}
	_ datasource.DataSourceWithConfigure = &instanceTypesSource{}
)

type instanceTypeVariantDatacenterModel struct {
	Name      types.String `tfsdk:"name"`
	Count     types.Int64  `tfsdk:"count"`
	PublicIps types.Bool   `tfsdk:"public_ips"`
}

type instanceTypeVariantModel struct {
	Name            types.String                         `tfsdk:"name"`
	CpuCount        types.Int64                          `tfsdk:"cpu_count"`
	LogicalCpuCount types.Int64                          `tfsdk:"logical_cpu_count"`
	GpuCount        types.Int64                          `tfsdk:"gpu_count"`
	Disk            types.Int64                          `tfsdk:"disk"`
	DRAM            types.Int64                          `tfsdk:"dram"`
	Vram            types.Int64                          `tfsdk:"vram"`
	CostPerHour     types.Float64                        `tfsdk:"cost_per_hour"`
	MigProfile      types.String                         `tfsdk:"mig_profile"`
	Datacenters     []instanceTypeVariantDatacenterModel `tfsdk:"datacenters"`
}

type instanceTypeModel struct {
	Name         types.String               `tfsdk:"name"`
	BrandShort   types.String               `tfsdk:"brand_short"`
	Manufacturer types.String               `tfsdk:"manufacturer"`
	Variants     []instanceTypeVariantModel `tfsdk:"variants"`
}

type listInstanceTypesModel struct {
	InstanceTypes []instanceTypeModel `tfsdk:"instance_types"`
}

type instanceTypesSource struct {
	client *cloudriftapi.HttpClient
}

func NewInstanceTypesDataSource() datasource.DataSource {
	return new(instanceTypesSource)
}

func (d *instanceTypesSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_types"
}

func (d *instanceTypesSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Read Instance Types",
		Attributes: map[string]schema.Attribute{
			"instance_types": schema.ListNestedAttribute{
				MarkdownDescription: "Known Instance Types",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							MarkdownDescription: "Name of the Instance Type",
							Computed:            true,
						},
						"brand_short": schema.StringAttribute{
							MarkdownDescription: "Short name of the Brand",
							Computed:            true,
						},
						"manufacturer": schema.StringAttribute{
							MarkdownDescription: "Name of the Manufacturer",
							Computed:            true,
						},
						"variants": schema.ListNestedAttribute{
							MarkdownDescription: "Variants of the Instance Type",
							Computed:            true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"name": schema.StringAttribute{
										MarkdownDescription: "Name of the Instance Type Variant",
										Computed:            true,
									},
									"cpu_count": schema.Int64Attribute{
										MarkdownDescription: "Number of CPUs",
										Computed:            true,
									},
									"logical_cpu_count": schema.Int64Attribute{
										MarkdownDescription: "Logical CPU count, equal to cpu_count",
										Computed:            true,
									},
									"gpu_count": schema.Int64Attribute{
										MarkdownDescription: "Number of GPUs",
										Computed:            true,
									},
									"disk": schema.Int64Attribute{
										MarkdownDescription: "Disk size",
										Computed:            true,
									},
									"dram": schema.Int64Attribute{
										MarkdownDescription: "DRAM size",
										Computed:            true,
									},
									"vram": schema.Int64Attribute{
										MarkdownDescription: "VRAM per GPU in bytes",
										Computed:            true,
									},
									"cost_per_hour": schema.Float64Attribute{
										MarkdownDescription: "Cost per Hour",
										Computed:            true,
									},
									"mig_profile": schema.StringAttribute{
										MarkdownDescription: "MIG profile name for fractional GPU allocation",
										Computed:            true,
									},
									"datacenters": schema.ListNestedAttribute{
										MarkdownDescription: "Datacenters for the Instance Variant Type",
										Computed:            true,
										NestedObject: schema.NestedAttributeObject{
											Attributes: map[string]schema.Attribute{
												"name": schema.StringAttribute{
													MarkdownDescription: "Name of the datacenter",
													Computed:            true,
												},
												"count": schema.Int64Attribute{
													MarkdownDescription: "Number of instances of this variant in the datacenter. Does not equal to the number of currently available instances in the datacenter of this variant",
													Computed:            true,
												},
												"public_ips": schema.BoolAttribute{
													MarkdownDescription: "Whether dedicated public IPs are available in this datacenter. When false, the datacenter uses a shared public IP with port forwarding",
													Computed:            true,
												},
											},
										},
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

func (d *instanceTypesSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*cloudriftapi.HttpClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected DataSource Configure Type",
			fmt.Sprintf("Expected *cloudriftapi.HttpClient, got: %T. Please report this issue to the provider developers.",
				req.ProviderData,
			),
		)
		return
	}

	d.client = client
}

func (d *instanceTypesSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var model listInstanceTypesModel
	diags := req.Config.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	t, err := d.client.ListInstanceTypes()
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading CloudRift Instance Types",
			"Could not list CloudRift Instance Types: "+err.Error(),
		)
		return
	}

	var instanceTypes []instanceTypeModel
	for _, t := range t.Data.InstanceTypes {
		i := instanceTypeModel{
			Name: types.StringValue(t.Name),
		}
		if t.BrandShort != nil {
			i.BrandShort = types.StringValue(*t.BrandShort)
		}
		if t.Manufacturer != nil {
			i.Manufacturer = types.StringValue(*t.Manufacturer)
		}

		for _, v := range t.Variants {
			n, err := variantModel(t, v)
			if err != nil {
				resp.Diagnostics.AddError(
					"Error reading CloudRift Instance Types",
					"Could not read variant "+v.Name+" of Instance Type "+t.Name+": "+err.Error(),
				)
				return
			}
			i.Variants = append(i.Variants, n)
		}
		instanceTypes = append(instanceTypes, i)
	}

	model.InstanceTypes = instanceTypes
	diags = resp.State.Set(ctx, &model)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// variantModel flattens a variant and its per-site availability into the
// provider schema, which predates API v070 and reports sizes in bytes.
func variantModel(t cloudriftapi.InstanceType, v cloudriftapi.InstanceVariantDefinition) (instanceTypeVariantModel, error) {
	n := instanceTypeVariantModel{
		// Renting takes "type.variant"; the API reports only the variant part.
		Name:     types.StringValue(t.Name + "." + v.Name),
		CpuCount: types.Int64Value(int64(v.CpuCount)),
		// Gone from the API, which reported it equal to cpu_count.
		LogicalCpuCount: types.Int64Value(int64(v.CpuCount)),
		GpuCount:        types.Int64Value(0),
		Vram:            types.Int64Value(0),
		CostPerHour:     types.Float64Value(float64(t.CostPerHour) * float64(v.PriceFraction.Numerator) / float64(v.PriceFraction.Denominator)),
	}

	disk, err := parseSize(v.Disk)
	if err != nil {
		return n, err
	}
	n.Disk = types.Int64Value(disk)

	dram, err := parseSize(v.Dram)
	if err != nil {
		return n, err
	}
	n.DRAM = types.Int64Value(dram)

	if v.Gpu != nil {
		// The union has no discriminator: a mismatched variant decodes to zero values.
		var vram string
		if whole, err := v.Gpu.AsVariantGpu0(); err == nil && whole.Whole.Count > 0 {
			n.GpuCount = types.Int64Value(int64(whole.Whole.Count))
			vram = whole.Whole.Vram
		} else if mig, err := v.Gpu.AsVariantGpu1(); err == nil {
			n.MigProfile = types.StringValue(mig.MigSlice.Profile)
			vram = mig.MigSlice.Vram
		}
		size, err := parseSize(vram)
		if err != nil {
			return n, err
		}
		n.Vram = types.Int64Value(size)
	}

	if t.Availability != nil {
		for _, site := range *t.Availability {
			for _, sv := range site.Variants {
				if sv.Name == v.Name {
					n.Datacenters = append(n.Datacenters, instanceTypeVariantDatacenterModel{
						Name:      types.StringValue(site.Site),
						Count:     types.Int64Value(int64(sv.Nodes)),
						PublicIps: types.BoolValue(site.PublicIps),
					})
				}
			}
		}
	}

	return n, nil
}

// parseSize converts an API size such as "128GiB" to bytes.
func parseSize(s string) (int64, error) {
	var n int64
	var unit string
	if _, err := fmt.Sscanf(s, "%d%s", &n, &unit); err != nil {
		return 0, fmt.Errorf("invalid size %q: %w", s, err)
	}
	shift, ok := map[string]int{"B": 0, "KiB": 10, "MiB": 20, "GiB": 30, "TiB": 40}[unit]
	if !ok {
		return 0, fmt.Errorf("invalid size %q: unknown unit", s)
	}
	return n << shift, nil
}
