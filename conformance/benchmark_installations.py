"""Same-host, two synthetic installed owners. No production state or benchmark estimates.

Run inside the offline namespace, with the exact candidate supplied by the supervisor.
This measures a token/issuer-based transport workload, not physical passkey or human time.
"""
import json
import os
import statistics
import time
from pathlib import Path

from test_installations import Installations, stop


def elapsed_ms(start):
    return (time.perf_counter()-start)*1000


def sample(processes):
    rss=0; ticks=0
    for proc in processes:
        text=Path(f"/proc/{proc.pid}/status").read_text()
        rss+=int(next(line for line in text.splitlines() if line.startswith("VmRSS:")).split()[1])
        stat=Path(f"/proc/{proc.pid}/stat").read_text().split(") ",1)[1].split()
        ticks+=int(stat[11])+int(stat[12])
    return rss, ticks*1000/os.sysconf("SC_CLK_TCK")


def summary(times):
    values=sorted(times)
    return {"count":len(values),"mean_ms":statistics.mean(values),"median_ms":statistics.median(values),
            "p95_ms":values[max(0,(95*len(values)+99)//100-1)]}


def main():
    case=Installations("test_black_book_management_and_references")
    setup=time.perf_counter()
    Installations.setUpClass()
    extract_ms=elapsed_ms(setup)
    try:
        begin=time.perf_counter();case.setUp()
        address,token,other_identity=case.start_book_peer()
        case.extra_peers={address:["127.0.0.1"]};case.book_env={"SSL_CERT_FILE":str(case.sdk_trust)}
        stop(case.backend);case.start_backend()
        other=lambda op,args=None:case.peer_call(address,token,op,args)
        case.call("identity");other("identity")
        install_ms=elapsed_ms(begin)
        processes=list({p.pid:p for p in (case.gateway_process,case.backend,case.book_peer["gateway"],case.book_peer["backend"])}.values())
        idle_rss,cpu_before=sample(processes)
        started=time.perf_counter()
        invitation=case.call("offer");rid=invitation["invitation"]["id"]
        other("claim",{"offer":invitation});case.call("approve",{"relationship_id":rid,"claimant":case.call("claimant",{"relationship_id":rid})})
        case.call("register",{"relationship_id":rid});other("register",{"relationship_id":rid})
        introduction_ms=elapsed_ms(started)
        case.call("note",{"relationship_id":rid,"text":"synthetic benchmark note"})
        deliveries=[];queries=[];peak=idle_rss
        for i in range(40):
            sender=case.call if i%2==0 else other
            start=time.perf_counter()
            packet=sender("send",{"relationship_id":rid,"body":"Synthetic ordinary benchmark message "+str(i)})
            sender("deliver",{"message_id":packet["id"]})
            deliveries.append(elapsed_ms(start))
            peak=max(peak,sample(processes)[0])
        for _ in range(25):
            start=time.perf_counter()
            case.call("messages",{"relationship_id":rid,"q":"benchmark","limit":20})
            queries.append(elapsed_ms(start))
        rss,cpu_after=sample(processes)
        stop(case.backend);stop(case.book_peer["backend"])
        print("BENCHMARK_JSON "+json.dumps({"release":(case.installed/"VERSION").read_text().strip(),
            "artifact_bytes":Path(os.environ["CYPHER_REVIEW_CANDIDATE"]).stat().st_size,
            "fixture_extract_and_independent_peer_build_ms":extract_ms,"cold_two_owner_token_setup_ms":install_ms,
            "introduction_ms":introduction_ms,"delivery":summary(deliveries),"search":summary(queries),
            "two_owner_process_count":len(processes),"idle_sum_rss_kib":idle_rss,"sampled_sum_rss_peak_kib":peak,
            "post_workload_sum_rss_kib":rss,"workload_service_cpu_ms":cpu_after-cpu_before,
            "two_correspondence_database_bytes":case.database.stat().st_size+case.book_peer["db"].stat().st_size,
            "scope":"ordinary synthetic MCP token/issuer flow; cached dependencies, no user or physical camera/passkey timing"},
            sort_keys=True),flush=True)
    finally:
        case.doCleanups();Installations.doClassCleanups()


if __name__=="__main__":
    main()
