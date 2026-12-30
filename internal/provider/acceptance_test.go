package provider

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/berops/terraform-provider-cloudrift/pkg/cloudriftapi"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// testAccPreCheck skips tests if CLOUDRIFT_TOKEN is not set.
func testAccPreCheck(t *testing.T) {
	t.Helper()
	if os.Getenv("CLOUDRIFT_TOKEN") == "" {
		t.Skip("CLOUDRIFT_TOKEN must be set for acceptance tests")
	}
}

// cheapestInstance holds the cheapest available instance type found via the API.
type cheapestInstance struct {
	variantName string
	datacenter  string
	costPerHour float64
}

// findCheapestAvailableInstance queries the CloudRift API and returns the
// cheapest instance variant that has at least one available node.
func findCheapestAvailableInstance(t *testing.T) cheapestInstance {
	t.Helper()

	token := os.Getenv("CLOUDRIFT_TOKEN")
	baseURL := os.Getenv("CLOUDRIFT_BASE_URL")
	teamID := os.Getenv("CLOUDRIFT_TEAM_ID")

	client, err := cloudriftapi.NewCustom(baseURL, token, cloudriftapi.ProtoUpcoming, teamID)
	if err != nil {
		t.Fatalf("failed to create CloudRift client: %v", err)
	}

	resp, err := client.ListInstanceTypes()
	if err != nil {
		t.Fatalf("failed to list instance types: %v", err)
	}

	best := cheapestInstance{costPerHour: math.MaxFloat64}

	for _, it := range resp.Data.InstanceTypes {
		if it.Availability == nil {
			continue
		}
		for _, v := range it.Variants {
			cost := float64(it.CostPerHour) * float64(v.PriceFraction.Numerator) / float64(v.PriceFraction.Denominator)
			if v.Gpu == nil || cost <= 0 || cost >= best.costPerHour {
				continue
			}
			// Find a site with a free node for this variant.
			for _, site := range *it.Availability {
				if slices.ContainsFunc(site.Variants, func(sv cloudriftapi.InstanceVariantAvailability) bool {
					return sv.Name == v.Name && sv.AvailableNodes > 0
				}) {
					best = cheapestInstance{
						variantName: it.Name + "." + v.Name,
						datacenter:  site.Site,
						costPerHour: cost,
					}
					break
				}
			}
		}
	}

	if best.variantName == "" {
		t.Fatal("no available instance types found")
	}

	t.Logf("cheapest available instance: %s in %s (%.2f cents/hr)", best.variantName, best.datacenter, best.costPerHour)
	return best
}

func TestAcc_InstanceTypesDataSource(t *testing.T) {
	testAccPreCheck(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
					provider "cloudrift" {}
					data "cloudrift_instance_types" "all" {}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.cloudrift_instance_types.all", "instance_types.#"),
				),
			},
		},
	})
}

func TestAcc_RecipesDataSource(t *testing.T) {
	testAccPreCheck(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
					provider "cloudrift" {}
					data "cloudrift_recipes" "all" {}
				`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.cloudrift_recipes.all", "groups.#"),
				),
			},
		},
	})
}

func TestAcc_SSHKeyResource(t *testing.T) {
	testAccPreCheck(t)

	sshPublicKey := os.Getenv("CLOUDRIFT_TEST_SSH_PUBLIC_KEY")
	if sshPublicKey == "" {
		t.Skip("CLOUDRIFT_TEST_SSH_PUBLIC_KEY must be set")
	}

	keyName := fmt.Sprintf("ci-test-%d", time.Now().UnixNano())

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					provider "cloudrift" {}

					resource "cloudrift_ssh_key" "test" {
						name       = %q
						public_key = %q
					}

					data "cloudrift_ssh_key" "lookup" {
						name = cloudrift_ssh_key.test.name
					}
				`, keyName, sshPublicKey),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cloudrift_ssh_key.test", "name", keyName),
					resource.TestCheckResourceAttrSet("cloudrift_ssh_key.test", "id"),
					resource.TestCheckResourceAttrPair(
						"data.cloudrift_ssh_key.lookup", "id",
						"cloudrift_ssh_key.test", "id",
					),
				),
			},
		},
	})
}

func TestAcc_VirtualMachineResource(t *testing.T) {
	testAccPreCheck(t)

	if os.Getenv("CLOUDRIFT_TEAM_ID") == "" {
		t.Skip("CLOUDRIFT_TEAM_ID must be set for VM tests")
	}

	sshPublicKey := os.Getenv("CLOUDRIFT_TEST_SSH_PUBLIC_KEY")
	if sshPublicKey == "" {
		t.Skip("CLOUDRIFT_TEST_SSH_PUBLIC_KEY must be set")
	}

	instance := findCheapestAvailableInstance(t)

	keyName := fmt.Sprintf("ci-test-vm-%d", time.Now().UnixNano())
	recipe := "Ubuntu 24.04 Server"

	// Name the VM after the PR (or "master" for non-PR runs) plus a random id,
	// so dashboard entries are traceable instead of randomly named.
	vmName := fmt.Sprintf("provider-test-master-%d", time.Now().UnixNano())
	if pr := os.Getenv("PR_NUMBER"); pr != "" {
		vmName = fmt.Sprintf("provider-test-pr-%s-%d", pr, time.Now().UnixNano())
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					provider "cloudrift" {}

					resource "cloudrift_ssh_key" "test" {
						name       = %q
						public_key = %q
					}

					resource "cloudrift_virtual_machine" "test" {
						name          = %q
						recipe        = %q
						datacenter    = %q
						instance_type = %q
						ssh_key_id    = cloudrift_ssh_key.test.id
					}
				`, keyName, sshPublicKey, vmName, recipe, instance.datacenter, instance.variantName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cloudrift_virtual_machine.test", "name", vmName),
					resource.TestCheckResourceAttrSet("cloudrift_virtual_machine.test", "id"),
					resource.TestCheckResourceAttrSet("cloudrift_virtual_machine.test", "public_ip"),
					resource.TestCheckResourceAttr("cloudrift_virtual_machine.test", "status", "Active"),
				),
			},
		},
	})
}

// pinnedUbuntuCloudImageURL is a dated (non-"current") Ubuntu 24.04 cloud
// image build, passed as a recipe URL instead of a catalog name to test custom
// images end-to-end against the real API.
const pinnedUbuntuCloudImageURL = "https://cloud-images.ubuntu.com/releases/noble/release-20260801/ubuntu-24.04-server-cloudimg-amd64.img"

func TestAcc_VirtualMachineResource_RecipeUrl(t *testing.T) {
	testAccPreCheck(t)

	if os.Getenv("CLOUDRIFT_TEAM_ID") == "" {
		t.Skip("CLOUDRIFT_TEAM_ID must be set for VM tests")
	}

	sshPublicKey := os.Getenv("CLOUDRIFT_TEST_SSH_PUBLIC_KEY")
	if sshPublicKey == "" {
		t.Skip("CLOUDRIFT_TEST_SSH_PUBLIC_KEY must be set")
	}

	instance := findCheapestAvailableInstance(t)

	keyName := fmt.Sprintf("ci-test-vm-image-url-%d", time.Now().UnixNano())

	vmName := fmt.Sprintf("provider-test-image-url-master-%d", time.Now().UnixNano())
	if pr := os.Getenv("PR_NUMBER"); pr != "" {
		vmName = fmt.Sprintf("provider-test-image-url-pr-%s-%d", pr, time.Now().UnixNano())
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					provider "cloudrift" {}

					resource "cloudrift_ssh_key" "test" {
						name       = %q
						public_key = %q
					}

					resource "cloudrift_virtual_machine" "test" {
						name          = %q
						recipe        = %q
						datacenter    = %q
						instance_type = %q
						ssh_key_id    = cloudrift_ssh_key.test.id
					}
				`, keyName, sshPublicKey, vmName, pinnedUbuntuCloudImageURL, instance.datacenter, instance.variantName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cloudrift_virtual_machine.test", "name", vmName),
					resource.TestCheckResourceAttr("cloudrift_virtual_machine.test", "recipe", pinnedUbuntuCloudImageURL),
					resource.TestCheckResourceAttrSet("cloudrift_virtual_machine.test", "id"),
					resource.TestCheckResourceAttrSet("cloudrift_virtual_machine.test", "public_ip"),
					resource.TestCheckResourceAttr("cloudrift_virtual_machine.test", "status", "Active"),
				),
			},
		},
	})
}
