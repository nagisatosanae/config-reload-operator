//go:build e2e

/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package e2e runs the quick start of the README on a kind cluster: the
// images built from this checkout, the Helm chart, the webhook, the
// controller, the kubelet and the watcher in Fluentd, all together.
//
// Run it with "make test-e2e". That makes the kind cluster, runs the test
// and deletes the cluster when the test passes.
package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	// The images are built from this checkout, so the test checks the code
	// you have, not a released version.
	managerImage = "config-reload-operator/manager:e2e"
	demoImage    = "config-reload-operator/demo-fluentd:e2e"

	// The same names as in the quick start.
	release             = "config-reload-operator"
	controllerNamespace = "config-reload-operator-system"
	chart               = "charts/config-reload-operator"
	crd                 = "configreloadpolicies.reload.nagisatosanae.github.io"
)

var (
	// kindCluster is the kind cluster the test runs on. Every kubectl and
	// helm command names it, so the test never touches another cluster. Give
	// it a cluster of its own: at the end the test deletes the namespace
	// "demo", the operator and its CRD there.
	kindCluster = os.Getenv("KIND_CLUSTER")
	// kind is the kind command. "make test-e2e" sets it to bin/kind.
	kind = os.Getenv("KIND")
)

func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "e2e suite")
}

var _ = BeforeSuite(func() {
	Expect(kindCluster).NotTo(BeEmpty(), "set KIND_CLUSTER, or run the test with make test-e2e")
	if kind == "" {
		kind = "kind"
	}

	SetDefaultEventuallyTimeout(time.Minute)
	SetDefaultEventuallyPollingInterval(2 * time.Second)

	By("building the manager and the demo image from this checkout")
	run("docker", "build", "-t", managerImage, ".")
	run("docker", "build", "-f", "demo/fluentd/Dockerfile", "-t", demoImage, ".")

	By("loading the images into the kind cluster")
	run(kind, "load", "docker-image", managerImage, demoImage, "--name", kindCluster)

	By("installing the operator with Helm")
	repository, tag, _ := strings.Cut(managerImage, ":")
	helm("upgrade", "--install", release, chart,
		"--namespace", controllerNamespace, "--create-namespace",
		"--set", "image.repository="+repository,
		"--set", "image.tag="+tag,
		"--set", "image.pullPolicy=Never",
		"--wait", "--timeout", "3m")
})

var _ = AfterSuite(func() {
	if kindCluster == "" {
		return
	}
	By("removing the demo, then the operator")
	report(tryKubectl("delete", "namespace", demoNamespace, "--ignore-not-found", "--timeout=2m"))
	report(output("helm", onCluster("--kube-context",
		"uninstall", release, "--namespace", controllerNamespace, "--ignore-not-found", "--wait")...))
	report(tryKubectl("delete", "namespace", controllerNamespace, "--ignore-not-found", "--timeout=2m"))
	// Helm installs the CRD but never updates or deletes it. Without this, a
	// kept cluster would run the next test with the CRD of this run.
	report(tryKubectl("delete", "crd", crd, "--ignore-not-found", "--timeout=2m"))
})

// kubectl runs kubectl on the test cluster and fails the test if it fails.
func kubectl(args ...string) string {
	GinkgoHelper()
	out, err := tryKubectl(args...)
	Expect(err).NotTo(HaveOccurred())
	return out
}

// tryKubectl runs kubectl on the test cluster and hands the error back.
func tryKubectl(args ...string) (string, error) {
	return output("kubectl", onCluster("--context", args...)...)
}

// tryApply gives a manifest to "kubectl apply" and hands the error back.
func tryApply(manifest string) (string, error) {
	return input(manifest, "kubectl", onCluster("--context", "apply", "-f", "-")...)
}

// helm runs helm on the test cluster and fails the test if it fails.
func helm(args ...string) string {
	GinkgoHelper()
	return run("helm", onCluster("--kube-context", args...)...)
}

// onCluster points a kubectl or helm command at the kind cluster.
func onCluster(flag string, args ...string) []string {
	return append([]string{flag, "kind-" + kindCluster}, args...)
}

// run runs a command from the repository root and fails the test if it
// fails. It returns what the command printed.
func run(name string, args ...string) string {
	GinkgoHelper()
	out, err := output(name, args...)
	Expect(err).NotTo(HaveOccurred())
	return out
}

// output runs a command from the repository root and returns its standard
// output. The error carries everything the command printed.
func output(name string, args ...string) (string, error) {
	return input("", name, args...)
}

// input is output with stdin for the command.
func input(stdin, name string, args ...string) (string, error) {
	_, _ = fmt.Fprintf(GinkgoWriter, "running: %s %s\n", name, strings.Join(args, " "))

	cmd := exec.Command(name, args...)
	cmd.Dir = "../.."
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w\n%s%s", name, strings.Join(args, " "), err, out, stderr.String())
	}
	return string(out), nil
}

// report prints a clean-up error without failing the suite.
func report(_ string, err error) {
	if err != nil {
		_, _ = fmt.Fprintf(GinkgoWriter, "clean-up: %v\n", err)
	}
}
