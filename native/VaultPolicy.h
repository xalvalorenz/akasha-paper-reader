// Include Security.h first (or supply its status constants in the test).
// Pure policy, no interaction with the user's Keychain.
#ifndef AKASHA_VAULT_POLICY_H
#define AKASHA_VAULT_POLICY_H
static inline int vaultMayAdd(int mayCreate, int status) {
    return mayCreate && status == errSecItemNotFound;
}
static inline const char *vaultFailureLine(int status) {
    switch (status) {
        case errSecUserCanceled: return "CANCELLED\n";
        case errSecAuthFailed: return "DENIED\n";
        case errSecInteractionNotAllowed: return "LOCKED\n";
        case errSecItemNotFound: return "MISSING\n";
        default: return "ERROR\n";
    }
}
#endif
