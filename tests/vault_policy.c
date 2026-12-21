// A simulated OSStatus input, no call or link to a system credential API.
#include <string.h>
#if defined(__APPLE__)
#include <Security/Security.h>
#else
enum { errSecItemNotFound = -25300, errSecUserCanceled = -128,
       errSecAuthFailed = -25293, errSecInteractionNotAllowed = -25308 };
#endif
#include "../native/VaultPolicy.h"
int main(void) {
    const struct { int status; const char *message; } cases[] = {
        {-128,"CANCELLED\n"}, {-25293,"DENIED\n"}, {-25308,"LOCKED\n"},
        {-25300,"MISSING\n"}, {-25299,"ERROR\n"}, {123,"ERROR\n"}, {0,"ERROR\n"}
    };
    for (unsigned i=0; i<sizeof cases / sizeof cases[0]; i++) {
        int status = cases[i].status;
        if (strcmp(vaultFailureLine(status),cases[i].message)) return 1;
        if (vaultMayAdd(0,status)) return 2;
        if (vaultMayAdd(1,status)!=(status==-25300)) return 3;
    }
    return 0;
}
