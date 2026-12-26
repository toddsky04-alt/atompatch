class Atompatch < Formula
  desc "Atomic transactional code patching engine with pre-commit AST and cross-file propagation verification"
  homepage "https://github.com/toddsky04-alt/atompatch"
  license "MIT"
  version "0.1.0"

  url "https://github.com/toddsky04-alt/atompatch/archive/refs/tags/v0.1.0.tar.gz"
  head "https://github.com/toddsky04-alt/atompatch.git", branch: "main"

  depends_on "go" => :build

  def install
    ldflags = %W[
      -s -w
      -X main.version=#{version}
      -X main.commit=homebrew
    ]
    system "go", "build", *std_go_args(ldflags: ldflags), "./cmd/atompatch"
  end

  test do
    assert_match "atompatch", shell_output("#{bin}/atompatch version")
    assert_match "ABORTED: CROSS-FILE PROPAGATION GATE", shell_output("#{bin}/atompatch demo")
  end
end
