package service

import (
	"context"
	"math"
	"os/exec"
	"sort"
	"strconv"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
)

// dramaMotionTailEnd 从固定 fps 的灰度帧序列检测「前段明显有动作、末段彻底冻帧罚站 ≥1.2 秒」的死静尾巴。
// 返回建议的新出点（以素材第 0 秒为基准）；返回 0 表示无需裁切。
// 判据经真实生成视频标定：动作段像素差 MAD 约 6–20，微呼吸/发丝微动约 1.2–3，模型冻帧罚站约 0.2–0.7。
// 因此阈值取 min(0.95, 峰值MAD*0.06)，仅剔除近乎不动的帧重复尾巴，保留呼吸微表演。
func dramaMotionTailEnd(gray []byte, frameW, frameH, fps int) float64 {
	if frameW <= 0 || frameH <= 0 || fps <= 0 {
		return 0
	}
	pixels := frameW * frameH
	n := len(gray) / pixels
	if n < fps*3 {
		return 0
	}
	totalDur := float64(n) / float64(fps)
	mads := make([]float64, n-1)
	for i := 1; i < n; i++ {
		sum := 0
		base, prev := i*pixels, (i-1)*pixels
		for j := 0; j < pixels; j++ {
			d := int(gray[base+j]) - int(gray[prev+j])
			if d < 0 {
				d = -d
			}
			sum += d
		}
		mads[i-1] = float64(sum) / float64(pixels)
	}
	bodyEnd := min(len(mads), max(10, int(math.Min(totalDur*0.6, 4.5)*float64(fps))))
	if bodyEnd < 5 {
		return 0
	}
	sample := append([]float64(nil), mads[:bodyEnd]...)
	sort.Float64s(sample)
	bodyPeak := sample[int(float64(len(sample))*0.75)]
	if bodyPeak < 2.5 {
		return 0 // 全片本身低运动（如落雪空镜/烛光特写），不按罚站裁切
	}
	stillThresh := math.Min(0.95, math.Max(0.5, bodyPeak*0.06))
	// 从末尾往前找连续死静段；允许中间夹 1 帧轻微衣摆/编码微跳（MAD < bridgeThresh）而不断开，
	// 一旦连续 2 帧明显运动（>= bridgeThresh）或 1 帧剧烈运动（>= stillThresh*2.2）则判定动作未结束。
	bridgeThresh := math.Max(1.45, stillThresh*1.35)
	hardStop := math.Max(1.5, stillThresh*2.2)
	kStart := -1
	branchedStill := 0
	for k := len(mads) - 1; k >= 0; k-- {
		v := mads[k]
		if v < stillThresh {
			if kStart < 0 {
				kStart = k
			} else {
				kStart = k
			}
			branchedStill++
			continue
		}
		// 桥接单帧微跳：前面已累积至少 3 个死静帧，且本帧低于 bridgeThresh
		if branchedStill >= 3 && v < bridgeThresh {
			kStart = k
			branchedStill = 0 // 桥接一次后重置计数，避免连续慢速漂移被一路桥接过去
			continue
		}
		_ = hardStop
		break
	}
	if kStart < 0 {
		return 0
	}
	// mads[kStart] 是第 kStart 帧到第 kStart+1 帧的变化；第 kStart+1 帧起进入死静画面
	firstFrozenFrame := kStart + 1
	cutAt := float64(firstFrozenFrame)/float64(fps) + 0.12
	if totalDur-cutAt < 0.75 || cutAt < 2.0 {
		return 0
	}
	return math.Round(cutAt*100) / 100
}

// dramaTailTrimFloor 计算镜头最早允许被尾裁到的下限秒数：不早于字幕结束+0.2s、估算台词说完时间，也不早于已生成 TTS 配音实际时长。
func dramaTailTrimFloor(shot model.DramaShot) float64 {
	floor := 0.0
	for _, sub := range shot.Subtitles {
		if sub.EndSec+0.2 > floor {
			floor = sub.EndSec + 0.2
		}
	}
	if shot.Dialogue != "" {
		voiceFloor := shot.DialogueStartSec + float64(dramaHanOnlyCount(shot.Dialogue))/4.5 + 0.35
		if voiceFloor > floor {
			floor = voiceFloor
		}
	}
	if shot.AudioDurationMS > 0 && shot.Dialogue != "" {
		ttsFloor := shot.DialogueStartSec + float64(shot.AudioDurationMS)/1000.0 + 0.15
		if ttsFloor > floor {
			floor = ttsFloor
		}
	}
	return floor
}

// applyDramaMotionTailTrim 本地零算力裁掉原片末尾模型罚站死静段；绝不早于台词字幕/配音结束，尊重手动裁切。
func applyDramaMotionTailTrim(ctx context.Context, shot *model.DramaShot, src string, duration float64) {
	if shot == nil || src == "" || !shot.TrimAuto || shot.ManualSubtitles || duration < 3.0 {
		return
	}
	limit := math.Min(duration, 20)
	scanCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(scanCtx, ffmpegBinary(), "-v", "error", "-threads", "1", "-i", src,
		"-t", strconv.FormatFloat(limit, 'f', 2, 64), "-an", "-vf", "fps=15,scale=36:64,format=gray", "-f", "rawvideo", "pipe:1").Output()
	if err != nil || len(raw) == 0 {
		return
	}
	cut := dramaMotionTailEnd(raw, 36, 64, 15)
	if cut <= 0 {
		return
	}
	if floor := dramaTailTrimFloor(*shot); floor > cut {
		cut = math.Round(floor*100) / 100
	}
	_, curEnd := dramaClipBounds(*shot, duration)
	if cut >= curEnd-0.2 || cut <= 1.5 || cut > duration {
		return
	}
	shot.TrimEndSec = &cut
}
