package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func Test_InstanceTypesDataSource(t *testing.T) {
	t.Parallel()

	server := defaultHttpTestServer(nil)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Read
			{
				Config: providerConfig(server.URL, "1.0") + `data "cloudrift_instance_types" "default" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.name", "test"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.name", "test.1"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.cpu_count", "10"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.logical_cpu_count", "10"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.gpu_count", "1"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.disk", "1099511627776"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.dram", "68719476736"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.vram", "25769803776"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.cost_per_hour", "85"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.datacenters.#", "2"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.datacenters.0.name", "dc-1"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.datacenters.0.count", "2"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.datacenters.0.public_ips", "true"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.0.datacenters.1.public_ips", "false"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.1.name", "test.mig"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.1.mig_profile", "1g.10gb"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.1.dram", "1610612736"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.1.vram", "10737418240"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.1.cost_per_hour", "42.5"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.1.datacenters.#", "1"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.2.gpu_count", "0"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.2.vram", "0"),
					resource.TestCheckResourceAttr("data.cloudrift_instance_types.default", "instance_types.0.variants.2.cost_per_hour", "21.25"),
				),
			},
		},
	})
}

func Test_ParseSize(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]int64{"5B": 5, "3KiB": 3 << 10, "1536MiB": 1536 << 20, "128GiB": 128 << 30, "2TiB": 2 << 40} {
		if got, err := parseSize(in); err != nil || got != want {
			t.Errorf("parseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "128", "GiB", "128GB", "128GiBx"} {
		if got, err := parseSize(in); err == nil {
			t.Errorf("parseSize(%q) = %d; want an error", in, got)
		}
	}
}
