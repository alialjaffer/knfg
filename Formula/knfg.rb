class Knfg < Formula
  desc "Manage kubeconfigs as named stores and switch between them"
  homepage "https://github.com/alialjaffer/knfg"
  url "https://github.com/alialjaffer/knfg/archive/refs/tags/v0.1.0.tar.gz"
  sha256 "0000000000000000000000000000000000000000000000000000000000000000"
  license "MIT"
  head "https://github.com/alialjaffer/knfg.git", branch: "main"

  depends_on "go" => :build

  def install
    ldflags = %W[-X github.com/alialjaffer/knfg/internal/knfg.version=#{version}]
    system "go", "build", *std_go_args(ldflags:), "./cmd/knfg"
    bash_completion.install "completions/knfg.bash" => "knfg"
    zsh_completion.install "completions/_knfg"
  end

  test do
    assert_match "knfg version #{version}", shell_output("#{bin}/knfg --version")

    ENV["KNFG_CONFIG_HOME"] = (testpath/"config").to_s
    system bin/"knfg", "init"
    assert_path_exists testpath/"config/knfg.yaml"
  end
end
