#!/usr/bin/env bash
set -euo pipefail

# Initialize at runtime: sysrepo's shared memory must belong to this container.
export NP2_MODULE_DIR=/usr/local/share/yang/modules/netopeer2
export LN2_MODULE_DIR=/usr/local/share/yang/modules/libnetconf2
export NP2_MODULE_PERMS=600
scripts=/usr/local/share/netopeer2/scripts
bash "$scripts/setup.sh"
sysrepoctl --install /usr/local/share/netconf-test.yang
bash "$scripts/merge_hostkey.sh"
USER=netconf bash "$scripts/merge_config.sh"

# Disable NACM so the integration tests can edit the DUT configuration.
printf '%s\n' '<nacm xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-acm"><enable-nacm>false</enable-nacm></nacm>' \
    | sysrepocfg --edit --datastore startup --format xml --module ietf-netconf-acm
sysrepocfg --copy-from startup --module ietf-netconf-acm
exec netopeer2-server -d -v2
