package com.markio520.cloudymusic

import android.app.Application
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.playback.PlaybackController

class CloudyApp : Application() {

    lateinit var repository: CloudyRepository
        private set

    lateinit var playback: PlaybackController
        private set

    override fun onCreate() {
        super.onCreate()
        repository = CloudyRepository(this)
        playback = PlaybackController(this, repository)
    }
}
