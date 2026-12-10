package css

import "testing"

func TestNewLoaderCapsBodyAndHonorsRestriction(t *testing.T) {
	t.Parallel()

	open, err := newLoader(false)
	if err != nil {
		t.Fatal(err)
	}

	if open.MaxBodySize != maxFetchBodyBytes || maxFetchBodyBytes != 32<<20 {
		t.Fatalf("MaxBodySize = %d, want 32 MiB", open.MaxBodySize)
	}

	if open.Network.BlockPrivateNetworks || open.Network.BlockCrossHostRedirects {
		t.Fatal("default loader must keep the permissive network policy")
	}

	strict, err := newLoader(true)
	if err != nil {
		t.Fatal(err)
	}

	if strict.MaxBodySize != maxFetchBodyBytes {
		t.Fatalf("restricted MaxBodySize = %d, want 32 MiB", strict.MaxBodySize)
	}

	if !strict.Network.BlockPrivateNetworks || !strict.Network.BlockCrossHostRedirects {
		t.Fatal("restricted loader must block private networks and cross-host redirects")
	}
}
