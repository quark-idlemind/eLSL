// Validate every llListStatistics operation against SL.  L=[2,4,6,8].
default {
    state_entry() {
        list L = [2, 4, 6, 8];
        llOwnerSay("\nRESULT: st_count=" + (string)llListStatistics(LIST_STAT_NUM_COUNT, L));
        llOwnerSay("\nRESULT: st_min=" + (string)llListStatistics(LIST_STAT_MIN, L));
        llOwnerSay("\nRESULT: st_max=" + (string)llListStatistics(LIST_STAT_MAX, L));
        llOwnerSay("\nRESULT: st_range=" + (string)llListStatistics(LIST_STAT_RANGE, L));
        llOwnerSay("\nRESULT: st_mean=" + (string)llListStatistics(LIST_STAT_MEAN, L));
        llOwnerSay("\nRESULT: st_median=" + (string)llListStatistics(LIST_STAT_MEDIAN, L));
        llOwnerSay("\nRESULT: st_sum=" + (string)llListStatistics(LIST_STAT_SUM, L));
        llOwnerSay("\nRESULT: st_sumsq=" + (string)llListStatistics(LIST_STAT_SUM_SQUARES, L));
        llOwnerSay("\nRESULT: st_std=" + (string)llListStatistics(LIST_STAT_STD_DEV, L));
        llOwnerSay("\nRESULT: st_geom=" + (string)llListStatistics(LIST_STAT_GEOMETRIC_MEAN, L));
        llOwnerSay("DONE");
    }
}
