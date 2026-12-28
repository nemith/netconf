// Clixon applications register their own notification streams.
#include <stdio.h>
#include <stdint.h>
#include <sys/time.h>
#include <cligen/cligen.h>
#include <clixon/clixon.h>

clixon_plugin_api *clixon_plugin_init(clixon_handle h)
{
    static clixon_plugin_api api = {
        .ca_name = "netconf-test",
        .ca_init = clixon_plugin_init,
    };
    if (stream_add(h, "NETCONF", "Test notifications", 0, NULL) < 0)
        return NULL;
    return &api;
}
