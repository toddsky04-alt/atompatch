#!/usr/bin/env python3
"""Generate publication-grade vector (PDF) and 300-DPI PNG figures for AtomPatch."""

import json
import os
import sys
import numpy as np
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

plt.rcParams.update({
    "font.family": "serif",
    "font.size": 8.5,
    "axes.titlesize": 9.5,
    "axes.titleweight": "bold",
    "axes.labelsize": 8.5,
    "xtick.labelsize": 7.8,
    "ytick.labelsize": 7.8,
    "legend.fontsize": 7.4,
    "axes.spines.top": False,
    "axes.spines.right": False,
    "axes.grid": True,
    "grid.alpha": 0.25,
    "grid.linestyle": "--",
    "pdf.fonttype": 42,
    "ps.fonttype": 42,
})

C_STRICT = "#64748b"   # slate
C_NAIVE = "#D55E00"    # vermilion (unsafe)
C_AP = "#009E73"       # teal-green (AtomPatch)
C_BLUE = "#0072B2"     # deep blue
C_GOLD = "#E69F00"     # amber
C_DARK = "#334155"


def save_fig(fig, out_dir, stem):
    fig.savefig(os.path.join(out_dir, f"{stem}.pdf"), bbox_inches="tight", dpi=300)
    fig.savefig(os.path.join(out_dir, f"{stem}.png"), bbox_inches="tight", dpi=300)
    plt.close(fig)


def plot_resolution(data, out_dir):
    s1 = data["study1_resolution"]
    classes = s1["classes"]
    resolvers = s1["resolvers"]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.5, 3.45), gridspec_kw={"width_ratios": [1.32, 1.0]})

    # Panel (a): Per-class success rate across 8 mutation/trap classes with explicit visual separator gap
    short_map = {
        "Exact Match (Control)": "Exact (Control)",
        "Stale Line-Number Drift": "Stale Line Offset",
        "Tab/Space Indent Drift": "Tab/Space Indent",
        "Trailing-Whitespace Drift": "Trailing Whitespace",
        "Minor Context/Comment Drift": "Context/Comment Drift",
        "Duplicate-Block Ambiguity Trap": "Trap: Symmetric Dup",
        "Asymmetric Near-Dup Trap": "Trap: Asym. Near-Dup",
        "Hallucinated-Block Trap": "Trap: Hallucinated",
    }
    labels = [short_map.get(c["class"], c["class"]) for c in classes]
    strict_v = [c["strict_rate_pct"] for c in classes]
    naive_v = [c["naive_fuzzy_rate_pct"] for c in classes]
    ap_v = [c["atompatch_rate_pct"] for c in classes]

    y = np.array([0.0, 1.0, 2.0, 3.0, 4.0, 5.65, 6.65, 7.65])
    h = 0.25
    ax1.barh(y - h, strict_v, height=h, color=C_STRICT, label="Strict StrReplace")
    ax1.barh(y, naive_v, height=h, color=C_NAIVE, label="Naive Fuzzy (delta=0)")
    ax1.barh(y + h, ap_v, height=h, color=C_AP, label="AtomPatch 4-Tier")
    ax1.axhline(4.82, color="#94a3b8", linestyle=":", linewidth=1.0)
    ax1.text(50, 4.82, "Valid Mutations (above)  |  Adversarial Traps (below)",
             fontsize=6.4, color="#334155", ha="center", va="center", style="italic",
             bbox=dict(boxstyle="round,pad=0.22", facecolor="white", edgecolor="#cbd5e1", lw=0.6))

    ax1.set_yticks(y)
    ax1.set_yticklabels(labels, fontsize=7.5)
    ax1.invert_yaxis()
    ax1.set_xlim(0, 110)
    ax1.set_xlabel("Class Accuracy (%)")
    ax1.set_title("(a) 8-Class Drift Recovery & Trap Safety (n=180)", pad=8)

    # Panel (b): Aggregate Recovery, Trap Safety (100 - Misapplication), and F1
    metrics = ["Valid\nRecovery", "Trap\nSafety", "Overall\nF1"]
    x = np.arange(len(metrics))
    w = 0.27
    r_strict, r_naive, r_ap = resolvers[0], resolvers[1], resolvers[2]
    vals_s = [r_strict["recovery_rate_pct"], 100.0 - r_strict["misapplication_pct"], r_strict["f1_pct"]]
    vals_n = [r_naive["recovery_rate_pct"], 100.0 - r_naive["misapplication_pct"], r_naive["f1_pct"]]
    vals_a = [r_ap["recovery_rate_pct"], 100.0 - r_ap["misapplication_pct"], r_ap["f1_pct"]]

    b1 = ax2.bar(x - w, vals_s, width=w, color=C_STRICT)
    b2 = ax2.bar(x, vals_n, width=w, color=C_NAIVE)
    b3 = ax2.bar(x + w, vals_a, width=w, color=C_AP)
    for idx in range(len(metrics)):
        # Stagger adjacent 100% labels cleanly so they never collide
        for bi, (bar, col, dy) in enumerate([
            (b1[idx], C_STRICT, 1.8),
            (b2[idx], C_NAIVE, 1.8 if idx != 0 else 7.5),
            (b3[idx], C_AP, 1.8),
        ]):
            v = bar.get_height()
            ax2.text(bar.get_x() + bar.get_width() / 2.0, v + dy, f"{v:.0f}%",
                     ha="center", va="bottom", fontsize=6.4,
                     fontweight="bold" if col == C_AP else "normal", color=col)

    ax2.set_xticks(x)
    ax2.set_xticklabels(metrics, fontsize=7.8)
    ax2.set_ylim(0, 120)
    ax2.set_ylabel("Score (%)")
    ax2.set_title("(b) Aggregate Recovery vs. Safety", pad=8)

    handles, leg_labels = ax1.get_legend_handles_labels()
    fig.legend(handles, leg_labels, loc="upper center", bbox_to_anchor=(0.5, 1.03),
               ncol=3, frameon=True, framealpha=0.95, fontsize=7.8)
    fig.tight_layout(rect=[0, 0, 1, 0.93], w_pad=1.5)
    save_fig(fig, out_dir, "fig_resolution")


def plot_atomic_propagation(data, out_dir):
    s2 = data["study2_atomic_propagation"]
    seq, ap = s2["engines"][0], s2["engines"][1]
    by_lang = s2["by_language"]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.4, 2.95), gridspec_kw={"width_ratios": [1.3, 1.0]})

    cats = ["Corrupted Repo\nState (CRSR ↓)", "Propagation\nF1 (↑)", "Syntax\nCaught (↑)", "Rollback\nIntegrity (↑)"]
    seq_v = [seq["crsr_pct"], seq["prop_f1_pct"], seq["syntax_intercepted"] / max(seq["syntax_total"], 1) * 100.0, seq["rollback_integrity_pct"]]
    ap_v = [ap["crsr_pct"], ap["prop_f1_pct"], ap["syntax_intercepted"] / max(ap["syntax_total"], 1) * 100.0, ap["rollback_integrity_pct"]]

    x = np.arange(len(cats))
    w = 0.34
    b1 = ax1.bar(x - w / 2, seq_v, width=w, color=C_NAIVE, label="Sequential Non-Atomic")
    b2 = ax1.bar(x + w / 2, ap_v, width=w, color=C_AP, label="AtomPatch ACID (3-Gate)")
    for b, v in zip(b1, seq_v):
        ax1.text(b.get_x() + b.get_width() / 2.0, v + 2.0, f"{v:.0f}%", ha="center", va="bottom", fontsize=7.2, color=C_NAIVE)
    for b, v in zip(b2, ap_v):
        ax1.text(b.get_x() + b.get_width() / 2.0, v + 2.0, f"{v:.0f}%", ha="center", va="bottom", fontsize=7.4, fontweight="bold", color=C_AP)

    ax1.set_xticks(x)
    ax1.set_xticklabels(cats, fontsize=7.3)
    ax1.set_ylim(0, 125)
    ax1.set_ylabel("Percentage (%)")
    ax1.set_title("(a) Multi-File Safety & Integrity (n=60)", pad=8)
    ax1.legend(loc="upper center", ncol=2, frameon=True, framealpha=0.95, fontsize=6.8, handlelength=1.2)

    langs = [l["language"].replace(" (go/ast)", "\n(go/ast)") for l in by_lang]
    lat_ms = [l["mean_gate_total_ms"] for l in by_lang]
    x2 = np.arange(len(langs))
    bars = ax2.bar(x2, lat_ms, width=0.52, color=[C_BLUE, C_GOLD, C_AP], edgecolor="white")
    for b, v in zip(bars, lat_ms):
        ax2.text(b.get_x() + b.get_width() / 2.0, v + 0.012, f"{v:.3f} ms",
                 ha="center", va="bottom", fontsize=7.6, fontweight="bold", color=C_DARK)

    g_txt = f"Mean Gate Split:\nResolve: {ap['mean_gate1_us']:.0f} us\nSyntax: {ap['mean_gate2_us']:.0f} us\nPropag.: {ap['mean_gate3_us']:.0f} us"
    ax2.text(0.97, 0.94, g_txt, transform=ax2.transAxes, ha="right", va="top", fontsize=6.8,
             bbox=dict(boxstyle="round,pad=0.35", facecolor="#f8fafc", edgecolor="#cbd5e1"))

    ax2.set_xticks(x2)
    ax2.set_xticklabels(langs, fontsize=7.8)
    ax2.set_ylim(0, max(lat_ms) * 1.48)
    ax2.set_ylabel("Mean Transaction Latency (ms)")
    ax2.set_title("(b) Sub-Millisecond 3-Gate Overhead", pad=8)

    fig.tight_layout(w_pad=1.6)
    save_fig(fig, out_dir, "fig_atomic_propagation")


def plot_interception_cost(data, out_dir):
    s3 = data["study3_interception_cost"]
    live = s3["live_latency"]
    costs = s3["repair_costs"]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.5, 3.15))

    # Panel (a): Log-scale Pre-Commit Gate Latency vs Live Test Subprocess (legend cleanly at top!)
    short_l = ["Go Arity\nvs go test", "Go Syntax\nvs go test", "Python Arity\nvs pytest"]
    ap_ms = [r["atompatch_gate_ms"] for r in live]
    ex_ms = [r["live_test_exec_ms"] for r in live]
    spds = [r["speedup_x"] for r in live]

    x = np.arange(len(short_l))
    w = 0.34
    ax1.bar(x - w / 2, ex_ms, width=w, color=C_NAIVE, label="Post-Commit Test")
    ax1.bar(x + w / 2, ap_ms, width=w, color=C_AP, label="AtomPatch Gate")
    ax1.set_yscale("log")
    for i, (em, am, sp) in enumerate(zip(ex_ms, ap_ms, spds)):
        ax1.text(i - w / 2, em * 1.22, f"{em:.0f}ms", ha="center", va="bottom", fontsize=6.7, color=C_NAIVE)
        ax1.text(i + w / 2, am * 1.38, f"{am:.3f}ms", ha="center", va="bottom", fontsize=6.6, fontweight="bold", color=C_AP)
        ax1.text(i, em * 3.1, f"{sp:,.0f}x faster", ha="center", va="bottom", fontsize=7.0, fontweight="bold",
                 color=C_BLUE, bbox=dict(boxstyle="round,pad=0.18", facecolor="#eff6ff", edgecolor=C_BLUE, lw=0.6))

    ax1.set_xticks(x)
    ax1.set_xticklabels(short_l, fontsize=7.6)
    ax1.set_ylim(0.01, 14000)
    ax1.set_ylabel("Fault Detection Latency (ms, log)")
    ax1.set_title("(a) Live Pre-Commit Speedup", pad=8)
    ax1.legend(loc="upper center", ncol=2, frameon=True, framealpha=0.95, fontsize=6.6, handlelength=1.2)

    # Panel (b): Two-Tier Cached Repair Cost across Anthropic, OpenAI, Gemini
    prov_labels = ["Anthropic\n($3 / 0.1x)", "OpenAI\n($2.5 / 0.5x)", "Gemini\n($1.25 / 0.25x)"]
    c_20 = [r["non_atomic_cost_usd"] for r in costs if abs(r["dirty_recovery1_prob"] - 0.20) < 1e-6]
    c_50 = [r["non_atomic_cost_usd"] for r in costs if abs(r["dirty_recovery1_prob"] - 0.50) < 1e-6]
    c_ap = [r["atompatch_cost_usd"] for r in costs if abs(r["dirty_recovery1_prob"] - 0.20) < 1e-6]
    red_20 = [r["cost_reduction_x"] for r in costs if abs(r["dirty_recovery1_prob"] - 0.20) < 1e-6]

    x2 = np.arange(len(prov_labels))
    w2 = 0.26
    ax2.bar(x2 - w2, c_20, width=w2, color=C_NAIVE, label="Non-Atomic (rho=0.20)")
    ax2.bar(x2, c_50, width=w2, color=C_GOLD, label="Non-Atomic (rho=0.50)")
    ax2.bar(x2 + w2, c_ap, width=w2, color=C_AP, label="AtomPatch Pre-Commit")
    for i, (v20, vap, rx) in enumerate(zip(c_20, c_ap, red_20)):
        ax2.text(i - w2, v20 + 0.008, f"${v20:.2f}", ha="center", va="bottom", fontsize=6.7, color=C_NAIVE)
        ax2.text(i + w2 + 0.04, vap + 0.008, f"${vap:.3f}\n({rx:.1f}x)", ha="center", va="bottom", fontsize=6.2, fontweight="bold", color=C_AP)

    ax2.set_xticks(x2)
    ax2.set_xticklabels(prov_labels, fontsize=7.6)
    ax2.set_xlim(-0.55, 2.65)
    ax2.set_ylim(0, max(c_20) * 1.28)
    ax2.set_ylabel("Expected Repair Cost (USD)")
    ax2.set_title("(b) Two-Tier Cached Repair Cost", pad=8)
    ax2.legend(loc="upper right", frameon=True, framealpha=0.95, fontsize=6.5)

    fig.tight_layout(w_pad=1.6)
    save_fig(fig, out_dir, "fig_interception_cost")


def plot_pareto_ablation(data, out_dir):
    s4 = data["study4_ablation_pareto"]
    abl = s4["ablation"]
    par = s4["pareto"]

    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(7.4, 3.05), gridspec_kw={"width_ratios": [1.05, 1.15]})

    short_st = ["Exact\nOnly", "+Indent\n(T2)", "+Fuzzy\n(T3)", "+Syntax\n(G2)", "+Prop.\n(Full)"]
    ys = [a["overall_safe_score_pct"] for a in abl]
    xs = np.arange(len(short_st))
    colors = ["#94a3b8", "#56B4E9", "#0072B2", "#E69F00", "#009E73"]
    bars = ax1.bar(xs, ys, width=0.58, color=colors, edgecolor="white")
    for b, v in zip(bars, ys):
        ax1.text(b.get_x() + b.get_width() / 2.0, v + 1.8, f"{v:.1f}%",
                 ha="center", va="bottom", fontsize=7.4, fontweight="bold", color=C_DARK)
    ax1.set_xticks(xs)
    ax1.set_xticklabels(short_st, fontsize=7.5)
    ax1.set_ylim(0, 114)
    ax1.set_ylabel("Overall Safe-Execution Score (%)")
    ax1.set_title("(a) 5-Stage Component Ablation (n=240)", pad=8)

    taus = sorted(list({p["tau"] for p in par}))
    deltas = sorted(list({p["delta"] for p in par}))
    grid = np.zeros((len(deltas), len(taus)))
    for p in par:
        r = deltas.index(p["delta"])
        c = taus.index(p["tau"])
        grid[r, c] = p["f1_pct"]

    ax2.grid(False)
    im = ax2.imshow(grid, cmap="YlGn", vmin=78, vmax=100, aspect="auto", origin="lower")
    for r in range(len(deltas)):
        for c in range(len(taus)):
            val = grid[r, c]
            txt_col = "white" if val >= 92 else "#1e293b"
            ax2.text(c, r, f"{val:.1f}", ha="center", va="center", fontsize=6.9,
                     fontweight="bold" if val >= 99.9 else "normal", color=txt_col)
    c_def = taus.index(0.86)
    r_def = deltas.index(0.08)
    rect = plt.Rectangle((c_def - 0.48, r_def - 0.48), 0.96, 0.96, fill=False, edgecolor="#f59e0b", linewidth=2.2)
    ax2.add_patch(rect)

    ax2.set_xticks(np.arange(len(taus)))
    ax2.set_xticklabels([f"{t:.2f}" for t in taus], fontsize=7.6)
    ax2.set_yticks(np.arange(len(deltas)))
    ax2.set_yticklabels([f"{d:.2f}" for d in deltas], fontsize=7.6)
    ax2.set_xlabel("Similarity Threshold τ")
    ax2.set_ylabel("Uniqueness Margin δ")
    ax2.set_title("(b) Dual-Gate (τ, δ) F1 Heatmap (Box=Default)", pad=8)
    cbar = fig.colorbar(im, ax=ax2, fraction=0.046, pad=0.04)
    cbar.set_label("F1 (%)", fontsize=7.5)
    cbar.ax.tick_params(labelsize=7.0)

    fig.tight_layout(w_pad=1.5)
    save_fig(fig, out_dir, "fig_pareto_ablation")


def main():
    json_path = sys.argv[1] if len(sys.argv) > 1 else "eval/results/benchmark_results.json"
    out_dir = sys.argv[2] if len(sys.argv) > 2 else "paper/figures"
    os.makedirs(out_dir, exist_ok=True)
    with open(json_path, "r", encoding="utf-8") as f:
        data = json.load(f)
    plot_resolution(data, out_dir)
    plot_atomic_propagation(data, out_dir)
    plot_interception_cost(data, out_dir)
    plot_pareto_ablation(data, out_dir)
    print(f"Generated 4 AtomPatch publication vector figures in {out_dir}")


if __name__ == "__main__":
    main()
