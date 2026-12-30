package architecture

import (
	"slices"
	"testing"
)

func TestProjectRoots(t *testing.T) {
	for _, v := range []struct {
		lang, sep string
		scopes    []string
		roots     []string
	}{
		{"java", ".", []string{"org.springframework.samples.petclinic", "org.springframework.samples.petclinic.vet"}, []string{"org.springframework.samples.petclinic"}},
		{"java", ".", []string{"com.acme.shop.domain"}, []string{"com.acme.shop"}},
		{"java", ".", []string{"app.domain", "app.infra"}, []string{"app"}},
		{"java", ".", []string{"com.acme"}, []string{"com.acme"}},
		{"cs", ".", []string{"Microsoft.Extensions.DependencyInjection", "System", "Acme.Shop.Domain", "Acme.Shop.Infra"}, []string{"Acme.Shop"}},
		{"cs", ".", []string{"Microsoft.eShopWeb.Web", "Microsoft.eShopWeb.Infrastructure"}, []string{"Microsoft.eShopWeb"}},
		{"php", "\\", []string{"App\\Models", "App\\Http\\Controllers"}, []string{"App"}},
	} {
		scopes := map[string]bool{}
		for _, s := range v.scopes {
			scopes[s] = true
		}
		if got := projectRoots(scopes, v.sep, v.lang); !slices.Equal(got, v.roots) {
			t.Errorf("%v: got %v, want %v", v.scopes, got, v.roots)
		}
	}
	if ownedName("com.acmelibrary.X", []string{"com.acme"}, ".") || !ownedName("com.acme.X", []string{"com.acme"}, ".") {
		t.Fatal("prefix must end on a separator")
	}
}
