{ go_1_27, fetchurl }:

# The source pin supplies the compiler version required by go.mod.
go_1_27.overrideAttrs {
  version = "1.27.5";
  src = fetchurl {
    url = "https://go.dev/dl/go1.27.5.src.tar.gz";
    hash = "sha256-cri6xmlmaxpycG8HA7q/iTbzFhg6/UzcR5rbKlmzR3k=";
  };
}
