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

package e2e

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	// The files of the quick start. The test uses them as they are, with
	// only the demo image changed.
	demoFile   = "demo/fluentd/k8s.yaml"
	policyFile = "config/samples/reload_v1alpha1_configreloadpolicy.yaml"

	demoNamespace = "demo"
	demoApp       = "fluentd-demo"
	policy        = "fluentd-reload"

	// kubeletSync is how long we wait for a changed ConfigMap to show up in
	// the Pod. The kubelet needs up to about a minute and a half.
	kubeletSync = 3 * time.Minute
)

// The records Fluentd writes for each config.
const (
	v1 = `{"config":"v1"}`
	v2 = `{"config":"v2"}`
	v3 = `{"config":"v3"}`
)

// The steps follow the quick start and build on each other.
var _ = Describe("The quick start", Ordered, func() {
	// uid is the Pod that must live through every config change.
	var uid string

	AfterEach(func() {
		if CurrentSpecReport().Failed() {
			showState()
		}
	})

	It("turns the demo Deployment down while it has no policy", func() {
		kubectl("create", "namespace", demoNamespace, "--save-config")

		_, err := tryApply(demo())
		Expect(err).To(MatchError(ContainSubstring(
			`no ConfigReloadPolicy in namespace "demo" points at Deployment "fluentd-demo"`)))

		_, err = tryKubectl("get", "deployment", demoApp, "-n", demoNamespace)
		Expect(err).To(MatchError(ContainSubstring("NotFound")))
	})

	It("gives the new Pod its settings when the policy is there", func() {
		kubectl("apply", "-f", policyFile)
		apply(demo())
		kubectl("rollout", "status", "deployment/"+demoApp, "-n", demoNamespace, "--timeout=3m")
		kubectl("wait", "--for=condition=Ready", "configreloadpolicy/"+policy, "-n", demoNamespace, "--timeout=60s")

		Expect(policyField(`.status.conditions[?(@.type=="Ready")].reason`)).To(Equal("Injected"))
		Expect(policyField(".status.pods")).To(Equal("1"))
		Expect(policyField(".status.injectedPods")).To(Equal("1"))

		Expect(podField(`.metadata.annotations.reload\.nagisatosanae\.github\.io/injected`)).
			To(HavePrefix("fluentd="))
		Expect(podField(`.spec.containers[0].env[?(@.name=="CONFIG_RELOAD_DIR")].value`)).
			To(Equal("/fluentd/etc"))
		Expect(kubectl("get", "deployment", demoApp, "-n", demoNamespace,
			"-o", "jsonpath={.spec.template.spec.volumes}")).To(BeEmpty(), "the Deployment was changed")

		Eventually(logs).Should(ContainSubstring("watching /fluentd/etc for pid"))
		Eventually(lastRecord).Should(Equal(v1))

		uid = podField(".metadata.uid")
	})

	It("reloads Fluentd in the same Pod when the config changes", func() {
		apply(demo(`"v1"`, `"v2"`))

		By("waiting for the kubelet to bring the new file into the Pod")
		Eventually(lastRecord).WithTimeout(kubeletSync).Should(Equal(v2))

		Expect(signalsSent()).To(Equal(1))
		expectSamePod(uid)
	})

	It("keeps the running config when the new one is broken", func() {
		apply(demo(`"v1"`, `"v2"`, "@type stdout", "@type stdot"))

		By("waiting for the watcher to turn the new config down")
		Eventually(logs).WithTimeout(kubeletSync).Should(ContainSubstring("check failed, not reloading"))

		Expect(logs()).To(ContainSubstring("Unknown output plugin 'stdot'"))
		Expect(signalsSent()).To(Equal(1), "a signal was sent for a broken config")
		Consistently(lastRecord, 5*time.Second, time.Second).Should(Equal(v2))
		expectSamePod(uid)
	})

	It("reloads while the webhook and the controller are stopped", func() {
		By("stopping the webhook and the controller")
		scaleOperator(0)
		DeferCleanup(scaleOperator, 1)
		Eventually(func() (string, error) {
			return tryKubectl("get", "pods", "-n", controllerNamespace, "-o", "name")
		}).Should(BeEmpty())

		By("changing only the ConfigMap, the one thing that needs no webhook")
		apply(configMap(demo(`"v1"`, `"v3"`)))

		Eventually(lastRecord).WithTimeout(kubeletSync).Should(Equal(v3))
		Expect(signalsSent()).To(Equal(2))
		expectSamePod(uid)
	})

	It("leaves the running Pod alone when the policy is deleted", func() {
		kubectl("delete", "-f", policyFile, "--timeout=1m")

		Consistently(podUID, 10*time.Second, 2*time.Second).Should(Equal(uid))
		expectSamePod(uid)
		Expect(podField(`.spec.containers[0].env[?(@.name=="CONFIG_RELOAD_DIR")].value`)).
			To(Equal("/fluentd/etc"))

		By("checking that a new Pod template is turned down now")
		_, err := tryKubectl("rollout", "restart", "deployment/"+demoApp, "-n", demoNamespace)
		Expect(err).To(MatchError(ContainSubstring("no ConfigReloadPolicy")))
	})
})

// imageLine is the line of the demo manifest that names the demo image.
var imageLine = regexp.MustCompile(`(?m)^(\s+image: ).*/demo-fluentd:.*$`)

// demo reads the demo manifest with the image built by the test. Each pair
// of old and new text is replaced, as the sed commands of the quick start
// do.
func demo(oldnew ...string) string {
	GinkgoHelper()
	data, err := os.ReadFile("../../" + demoFile)
	Expect(err).NotTo(HaveOccurred())

	manifest := imageLine.ReplaceAllString(string(data), "${1}"+demoImage)
	Expect(manifest).To(ContainSubstring(demoImage), "no image line in "+demoFile)
	return strings.NewReplacer(oldnew...).Replace(manifest)
}

// configMap returns the ConfigMap of a manifest. Applying the whole demo
// would also send the Deployment through the webhook.
func configMap(manifest string) string {
	GinkgoHelper()
	for doc := range strings.SplitSeq(manifest, "\n---\n") {
		if strings.Contains(doc, "\nkind: ConfigMap\n") {
			return doc
		}
	}
	Fail("no ConfigMap in " + demoFile)
	return ""
}

// apply applies a manifest and fails the test if that fails.
func apply(manifest string) {
	GinkgoHelper()
	_, err := tryApply(manifest)
	Expect(err).NotTo(HaveOccurred())
}

// scaleOperator sets the number of webhook and controller Pods and waits
// for them. The chart starts two webhook Pods and one controller Pod.
func scaleOperator(controllerPods int) {
	GinkgoHelper()
	webhookPods := 2 * controllerPods
	kubectl("scale", "deployment/"+release, "-n", controllerNamespace,
		fmt.Sprintf("--replicas=%d", controllerPods))
	kubectl("scale", "deployment/"+release+"-webhook", "-n", controllerNamespace,
		fmt.Sprintf("--replicas=%d", webhookPods))
	if controllerPods > 0 {
		kubectl("rollout", "status", "deployment/"+release, "-n", controllerNamespace, "--timeout=2m")
		kubectl("rollout", "status", "deployment/"+release+"-webhook", "-n", controllerNamespace, "--timeout=2m")
	}
}

// expectSamePod checks that the demo Pod is the one we started with, and
// that its container did not restart.
func expectSamePod(uid string) {
	GinkgoHelper()
	Expect(podField(".metadata.uid")).To(Equal(uid), "the Pod was replaced")
	Expect(podField(".status.containerStatuses[0].restartCount")).To(Equal("0"), "the container restarted")
}

// logs returns the log of the demo container. The watcher and Fluentd both
// write to it.
func logs() (string, error) {
	return tryKubectl("logs", "-n", demoNamespace, "deployment/"+demoApp)
}

// lastRecord returns the last record Fluentd wrote, for example
// {"config":"v1"}.
func lastRecord() (string, error) {
	out, err := tryKubectl("logs", "-n", demoNamespace, "deployment/"+demoApp, "--tail=20")
	for _, line := range slices.Backward(strings.Split(strings.TrimSpace(out), "\n")) {
		if _, record, found := strings.Cut(line, " demo: "); found {
			return record, err
		}
	}
	return "", err
}

// signalsSent counts how many times the watcher sent the reload signal.
func signalsSent() (int, error) {
	out, err := logs()
	return strings.Count(out, "sending SIGHUP"), err
}

// podUID returns the uid of the demo Pod.
func podUID() (string, error) {
	return tryKubectl("get", "pods", "-n", demoNamespace, "-l", "app="+demoApp,
		"-o", "jsonpath={.items[0].metadata.uid}")
}

// podField reads one field of the demo Pod, for example ".metadata.uid".
func podField(path string) string {
	GinkgoHelper()
	return kubectl("get", "pods", "-n", demoNamespace, "-l", "app="+demoApp,
		"-o", "jsonpath={.items[0]"+path+"}")
}

// policyField reads one field of the policy.
func policyField(path string) string {
	GinkgoHelper()
	return kubectl("get", "configreloadpolicy", policy, "-n", demoNamespace, "-o", "jsonpath={"+path+"}")
}

// showState prints what helps to find out why a step failed.
func showState() {
	for _, command := range []string{
		"get configreloadpolicies,deployments,pods -o wide -n " + demoNamespace,
		"get configreloadpolicies -o yaml -n " + demoNamespace,
		"logs deployment/" + demoApp + " --tail=50 -n " + demoNamespace,
		"get pods -o wide -n " + controllerNamespace,
		"logs --selector=app.kubernetes.io/instance=" + release + " --tail=50 --prefix -n " + controllerNamespace,
		"get events --sort-by=.lastTimestamp -n " + demoNamespace,
	} {
		out, err := tryKubectl(strings.Fields(command)...)
		if err != nil {
			out = err.Error()
		}
		_, _ = fmt.Fprintf(GinkgoWriter, "--- kubectl %s\n%s\n", command, out)
	}
}
