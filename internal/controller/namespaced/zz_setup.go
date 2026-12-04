// SPDX-FileCopyrightText: 2024 The Crossplane Authors <https://crossplane.io>
//
// SPDX-License-Identifier: Apache-2.0

package controller

import (
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/crossplane/upjet/v2/pkg/controller"

	authenticationconfiguration "github.com/cleura/crossplane-provider-cleura/internal/controller/namespaced/gardener/authenticationconfiguration"
	shoot "github.com/cleura/crossplane-provider-cleura/internal/controller/namespaced/gardener/shoot"
	project "github.com/cleura/crossplane-provider-cleura/internal/controller/namespaced/openstack/project"
	roleassignment "github.com/cleura/crossplane-provider-cleura/internal/controller/namespaced/openstack/roleassignment"
	user "github.com/cleura/crossplane-provider-cleura/internal/controller/namespaced/openstack/user"
	volumerecoveryservice "github.com/cleura/crossplane-provider-cleura/internal/controller/namespaced/openstack/volumerecoveryservice"
	providerconfig "github.com/cleura/crossplane-provider-cleura/internal/controller/namespaced/providerconfig"
)

// Setup creates all controllers with the supplied logger and adds them to
// the supplied manager.
func Setup(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		authenticationconfiguration.Setup,
		shoot.Setup,
		project.Setup,
		roleassignment.Setup,
		user.Setup,
		volumerecoveryservice.Setup,
		providerconfig.Setup,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupGated creates all controllers with the supplied logger and adds them to
// the supplied manager gated.
func SetupGated(mgr ctrl.Manager, o controller.Options) error {
	for _, setup := range []func(ctrl.Manager, controller.Options) error{
		authenticationconfiguration.SetupGated,
		shoot.SetupGated,
		project.SetupGated,
		roleassignment.SetupGated,
		user.SetupGated,
		volumerecoveryservice.SetupGated,
		providerconfig.SetupGated,
	} {
		if err := setup(mgr, o); err != nil {
			return err
		}
	}
	return nil
}

// SetupWebhookWithManager registers conversion webhooks for all resource kinds in the group.
func SetupWebhookWithManager(mgr ctrl.Manager) error {
	for _, setup := range []func(ctrl.Manager) error{
		authenticationconfiguration.SetupWebhookWithManager,
		shoot.SetupWebhookWithManager,
		project.SetupWebhookWithManager,
		roleassignment.SetupWebhookWithManager,
		user.SetupWebhookWithManager,
		volumerecoveryservice.SetupWebhookWithManager,
		providerconfig.SetupWebhookWithManager,
	} {
		if err := setup(mgr); err != nil {
			return err
		}
	}
	return nil
}
