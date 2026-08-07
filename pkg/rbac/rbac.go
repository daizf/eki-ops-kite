package rbac

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/zxh326/kite/pkg/common"
	"github.com/zxh326/kite/pkg/model"
	"k8s.io/klog/v2"
)

// CanAccess checks if user/oidcGroup can access resource with verb in cluster/namespace
func CanAccess(user model.User, resource, verb, cluster, namespace string) bool {
	roles := GetUserRoles(user)
	for _, role := range roles {
		if match(role.Clusters, cluster) &&
			match(role.Namespaces, namespace) &&
			match(role.Resources, resource) &&
			(match(role.Verbs, verb) || (verb == string(common.VerbPatch) && match(role.Verbs, string(common.VerbUpdate)))) {
			klog.V(1).Infof("RBAC Check - User: %s, OIDC Groups: %v, Resource: %s, Verb: %s, Cluster: %s, Namespace: %s, Hit Role: %v",
				user.Key(), user.OIDCGroups, resource, verb, cluster, namespace, role.Name)
			return true
		}
	}
	klog.V(1).Infof("RBAC Check - User: %s, OIDC Groups: %v, Resource: %s, Verb: %s, Cluster: %s, Namespace: %s, No Access",
		user.Key(), user.OIDCGroups, resource, verb, cluster, namespace)
	return false
}

// CanAccessClusterByName checks if a user can access a cluster by its name
// (simple name-based check, no category/tag matching). For full RBAC including
// categories and tags, use CanAccessCluster with a *model.Cluster.
func CanAccessClusterByName(user model.User, name string) bool {
	if name == "" {
		return false
	}
	roles := GetUserRoles(user)
	for _, role := range roles {
		if match(role.Clusters, name) {
			return true
		}
	}
	return false
}

func CanAccessCluster(user model.User, cluster *model.Cluster) bool {
	if cluster == nil {
		return false
	}
	roles := GetUserRoles(user)
	tags := cluster.GetTags()
	category := cluster.Category
	for _, role := range roles {
		if match(role.Clusters, cluster.Name) &&
			matchClusterAttr(role.ClusterCategories, category) &&
			matchClusterTags(role.ClusterTags, tags) {
			return true
		}
	}
	return false
}

// matchClusterAttr matches a cluster attribute (e.g. Category) against role
// patterns. An empty pattern list or a "*" entry means "allow any" (this keeps
// existing DB rows — which predate the field — backward compatible).
func matchClusterAttr(patterns []string, val string) bool {
	if len(patterns) == 0 || contains(patterns, "*") {
		return true
	}
	return match(patterns, val)
}

// matchClusterTags matches a cluster's tag set against role tag patterns.
// An empty pattern list or a "*" entry means "allow any". Otherwise the
// cluster must have at least one tag that matches one of the role patterns.
func matchClusterTags(patterns []string, clusterTags []string) bool {
	if len(patterns) == 0 || contains(patterns, "*") {
		return true
	}
	for _, tag := range clusterTags {
		if match(patterns, tag) {
			return true
		}
	}
	return false
}

func CanAccessNamespace(user model.User, cluster, name string) bool {
	roles := GetUserRoles(user)
	for _, role := range roles {
		if match(role.Clusters, cluster) && match(role.Namespaces, name) {
			return true
		}
	}
	return false
}

// GetUserRoles returns all roles for a user/oidcGroups
func GetUserRoles(user model.User) []common.Role {
	if user.Roles != nil {
		return user.Roles
	}
	rolesMap := make(map[string]common.Role)
	rwlock.RLock()
	defer rwlock.RUnlock()
	for _, mapping := range RBACConfig.RoleMapping {
		if contains(mapping.Users, "*") || contains(mapping.Users, user.Key()) {
			if r := findRole(mapping.Name); r != nil {
				rolesMap[r.Name] = *r
			}
		}
		for _, group := range user.OIDCGroups {
			if contains(mapping.OIDCGroups, group) {
				if r := findRole(mapping.Name); r != nil {
					rolesMap[r.Name] = *r
				}
			}
		}
	}
	roles := make([]common.Role, 0, len(rolesMap))
	for _, role := range rolesMap {
		roles = append(roles, role)
	}
	return roles
}

func findRole(name string) *common.Role {
	rwlock.RLock()
	defer rwlock.RUnlock()
	for _, r := range RBACConfig.Roles {
		if r.Name == name {
			return &r
		}
	}
	return nil
}

func match(list []string, val string) bool {
	for _, v := range list {
		if len(v) > 1 && strings.HasPrefix(v, "!") {
			if v[1:] == val {
				return false
			}
		}
		if v == "*" || v == val {
			return true
		}

		re, err := regexp.Compile("^(?:" + v + ")$")
		if err != nil {
			klog.Error(err)
			continue
		}
		if re.MatchString(val) {
			return true
		}
	}
	return false
}

func contains(list []string, val string) bool {
	return slices.Contains(list, val)
}

func NoAccess(user, verb, resource, ns, cluster string) string {
	if ns == "" {
		return fmt.Sprintf("user %s does not have permission to %s %s on cluster %s",
			user, verb, resource, cluster)
	}
	if ns == common.AllNamespaces {
		ns = "All"
	}
	return fmt.Sprintf("user %s does not have permission to %s %s in namespace %s on cluster %s",
		user, verb, resource, ns, cluster)
}

func UserHasRole(user model.User, roleName string) bool {
	roles := GetUserRoles(user)
	for _, role := range roles {
		if role.Name == roleName {
			return true
		}
	}
	return false
}

// IsApprover checks if user has the approver role
func IsApprover(user model.User) bool {
	return UserHasRole(user, model.DefaultApproverRole.Name)
}

// CanApproveRequest checks if user can approve a specific request.
// Admin can approve any request. Approver can approve requests assigned to them.
func CanApproveRequest(user model.User, assigneeID *uint) bool {
	if UserHasRole(user, model.DefaultAdminRole.Name) {
		return true
	}
	if !IsApprover(user) {
		return false
	}
	if assigneeID == nil {
		return false
	}
	return *assigneeID == user.ID
}
