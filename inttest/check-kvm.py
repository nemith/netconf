"""Check that this Linux x86 host can actually create a KVM VM."""

import fcntl
import os
import platform
import sys

try:
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        raise RuntimeError("the vendor VM targets require an x86_64 Linux Docker host")
    with open("/dev/kvm", "rb+", buffering=0) as kvm:
        if fcntl.ioctl(kvm, 0xAE00, 0) != 12:  # KVM_GET_API_VERSION
            raise RuntimeError("unsupported KVM API version")
        vm = fcntl.ioctl(kvm, 0xAE01, 0)  # KVM_CREATE_VM
        os.close(vm)
except (OSError, RuntimeError) as error:
    sys.exit(f"KVM unavailable: {error}. Use a runner exposing usable /dev/kvm.")
print("KVM available: created and closed a test VM")
